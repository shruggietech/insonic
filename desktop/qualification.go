// SPDX-License-Identifier: Apache-2.0
package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/shruggietech/insonic/internal/answers"
	"github.com/shruggietech/insonic/internal/app"
	"github.com/shruggietech/insonic/internal/assistance"
	"github.com/shruggietech/insonic/internal/backup"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/library"
	"github.com/shruggietech/insonic/internal/models"
	"github.com/shruggietech/insonic/internal/packageenv"
	"github.com/shruggietech/insonic/internal/processing"
	"github.com/shruggietech/insonic/internal/qualificationtiming"
	"github.com/shruggietech/insonic/internal/subtitles"
	"github.com/shruggietech/insonic/internal/workspace"
)

var qualificationModels struct {
	sync.Mutex
	server *httptest.Server
}

func closeQualificationModelSource() {
	qualificationModels.Lock()
	server := qualificationModels.server
	qualificationModels.server = nil
	qualificationModels.Unlock()
	if server != nil {
		server.Close()
	}
}

// The native journey serves only tiny literal fixture bytes. These are never
// engine weights and no inference consumer is invoked during qualification.
func qualificationModelManifest() models.Manifest {
	closeQualificationModelSource()
	payload := []byte("synthetic model acquisition fixture\n")
	digest := sha256.Sum256(payload)
	var manifest models.Manifest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/catalog" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"kind": "model-catalog", "schema_version": contracts.Version, "entries": []any{map[string]any{"selector": "tiny", "manifest": manifest}}})
			return
		}
		if r.URL.Path != "/bytes" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(payload)
	}))
	manifest = models.Manifest{Kind: "base-model-manifest", Version: contracts.Version, Name: "native-acquisition-fixture", ModelVersion: "1", Revision: "synthetic-immutable-1", License: "test-fixture", Capabilities: []string{"transcription"}}
	for _, role := range []string{"config.json", "model.bin", "tokenizer.json", "vocabulary.txt"} {
		manifest.Files = append(manifest.Files, models.File{Role: role, SHA256: hex.EncodeToString(digest[:]), Size: int64(len(payload)), URL: server.URL + "/bytes", LocalHTTP: true})
	}
	qualificationModels.Lock()
	qualificationModels.server = server
	qualificationModels.Unlock()
	return manifest
}

// QualificationStartsHidden keeps native smoke tests out of the foreground.
func QualificationStartsHidden(smoke bool) bool { return smoke }

// QualificationData contains controlled fixture inputs only in the explicit
// native-webview qualification process. Ordinary desktop sessions return none.
func (b *Bridge) NativeQualificationData() contracts.Response {
	b.mu.RLock()
	// Wails serializes after this method releases the lock. The top-level
	// observation map changes during help dispatch; fixture inputs are immutable.
	data := maps.Clone(b.qualification)
	if data != nil && data["alternate_id"] != nil {
		data["workspace_picker_remaining"] = len(b.qualificationPicker)
	}
	b.mu.RUnlock()
	if output, ok := data["original_output"].(string); ok {
		if original, err := os.ReadFile(output); err == nil {
			digest := sha256.Sum256(original)
			data["exported_original_verified"] = hex.EncodeToString(digest[:]) == data["original_sha256"] && len(original) == data["original_size"]
		}
	}
	return contracts.Response{Kind: "runtime-response", Version: contracts.Version, Result: data}
}

func SetQualificationMenu(b *Bridge, click func(string) bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.qualification != nil {
		b.qualificationMenu = click
	}
}

// QualificationMenuAction invokes the registered native callback by visible
// label in a disposable package run. Ordinary sessions have no callback.
func (b *Bridge) QualificationMenuAction(label string) bool {
	b.mu.RLock()
	click := b.qualificationMenu
	b.mu.RUnlock()
	return click != nil && click(label)
}

// PrepareSwitchQualification seeds one similarly named recording and exposes
// only disposable paths to the explicitly elected desktop qualification.
func PrepareSwitchQualification(ctx context.Context, b *Bridge, alternate *workspace.Workspace) error {
	source, _ := b.qualification["audio_path"].(string)
	input := library.ImportRequest{Kind: "import-manifest", Version: contracts.Version,
		Items: []library.Item{{Source: source, Title: "Desktop qualification audio", NewEntry: true}}}
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	other := &Bridge{Workspace: alternate}
	result := other.Operate(contracts.Request{Operation: "media.import", Data: raw})
	if result.Error != nil {
		return result.Error
	}
	queued, _ := result.Result.(map[string]any)
	id, _ := queued["work_id"].(string)
	if !contracts.ValidID(id) {
		return contracts.Fail("invalid_request")
	}
	tick := time.NewTicker(80 * time.Millisecond)
	defer tick.Stop()
	for {
		job := other.Operate(contracts.Request{Operation: "work.show", ItemID: id})
		if job.Error != nil {
			return job.Error
		}
		value, _ := job.Result.(map[string]any)
		switch value["state"] {
		case "succeeded":
			b.mu.Lock()
			b.qualification["primary_path"] = b.Workspace.Root
			b.qualification["primary_label"] = b.Workspace.Config.DisplayName
			b.qualification["alternate_path"] = alternate.Root
			b.qualification["alternate_id"] = alternate.Config.WorkspaceID
			b.qualification["alternate_label"] = alternate.Config.DisplayName
			b.qualification["compact_virtual_display"] = runtime.GOOS == "linux" && os.Getenv("INSONIC_QUALIFICATION_XVFB") == "1"
			b.qualificationPicker = []string{"", alternate.Root}
			b.mu.Unlock()
			return nil
		case "failed", "cancelled", "interrupted":
			return contracts.Fail("operation_failed")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// QualificationAnswer quotes the actual evidence passed through the normal
// synthesis contract. The disposable native journey makes no model request.
func QualificationAnswer(_ context.Context, in assistance.Request, _ assistance.Config) (assistance.Generated, error) {
	var input answers.SynthesisRequest
	if err := json.Unmarshal(in.Context, &input); err != nil {
		return assistance.Generated{}, err
	}
	seen := make(map[string]bool)
	envelope := answers.Envelope{Version: contracts.Version, PackageID: input.PackageID, State: "partial"}
	for _, item := range input.Evidence {
		if seen[item.Family] {
			continue
		}
		seen[item.Family] = true
		envelope.Claims = append(envelope.Claims, answers.Claim{ID: fmt.Sprintf("fixture-%d", len(seen)), Kind: "quote", Text: item.Text, Support: "supported", Citations: []answers.Citation{{EvidenceID: item.ID, Reference: item.Reference, Quote: item.Text}}})
	}
	if len(envelope.Claims) != 2 {
		return assistance.Generated{}, contracts.Fail("operation_failed")
	}
	raw, err := json.Marshal(envelope)
	return assistance.Generated{Raw: raw, ObservedRoute: "local"}, err
}

// QualificationStep emits bounded fixture-only progress, never paths or values.
// Ordinary sessions cannot activate the diagnostic by calling the bound method.
func (b *Bridge) QualificationStep(step string) bool {
	return b.qualificationObserver().record(step)
}

// QualificationProgress receives a separate browser monotonic clock. Ordinary
// sessions cannot activate the observer; fixed stages carry no paths or values.
func (b *Bridge) QualificationProgress(step string, elapsedMilliseconds float64) bool {
	return b.qualificationObserver().recordFrontend(step, elapsedMilliseconds)
}

func (b *Bridge) qualificationObserver() *qualificationProgress {
	b.mu.Lock()
	if b.qualification == nil {
		b.mu.Unlock()
		return nil
	}
	if b.qualificationProgress == nil {
		b.qualificationProgress = newQualificationProgress("gui", os.Stderr, time.Now)
	}
	progress := b.qualificationProgress
	b.mu.Unlock()
	return progress
}

// ConfigureQualificationTools supplies source-build companions to a disposable
// test workspace. Extracted packages must exercise their installed defaults.
func ConfigureQualificationTools(w *workspace.Workspace) error {
	_, installed, err := packageenv.Defaults()
	if err != nil || installed {
		return err
	}
	path := os.Getenv("INSONIC_LIBRARY_TOOLS_FILE")
	if path == "" {
		path = filepath.Join("build", "native", "media-tools.json")
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 1<<20 {
		return contracts.Fail("unavailable")
	}
	var tools library.Tools
	if json.Unmarshal(raw, &tools) != nil {
		return contracts.Fail("invalid_request")
	}
	if err = os.WriteFile(filepath.Join(w.Control, "media-tools.json"), raw, 0600); err != nil {
		return err
	}
	cueson := os.Getenv("CUESON_EXECUTABLE")
	if cueson == "" {
		return contracts.Fail("unavailable")
	}
	bytes, err := os.ReadFile(cueson)
	if err != nil {
		return contracts.Fail("unavailable")
	}
	digest := sha256.Sum256(bytes)
	config := app.ProcessingTools{Kind: "processing-tools", Version: contracts.Version,
		Cueson: subtitles.Tool{Executable: cueson, ExecutableSHA256: hex.EncodeToString(digest[:])}, Processing: processing.Config{FFmpeg: tools.FFmpeg}}
	if err = app.ValidateProcessingTools(config); err != nil {
		return err
	}
	raw, _ = json.Marshal(config)
	return os.WriteFile(filepath.Join(w.Control, "processing-tools.json"), raw, 0600)
}

// PrepareWebviewQualification admits real media and assembles supplied subtitles
// with deterministic external turns. It does not call recognition/diarization.
func PrepareWebviewQualification(b *Bridge) error {
	root := os.Getenv("INSONIC_DESKTOP_FIXTURE_DIRECTORY")
	if root == "" {
		root = filepath.Join("tests", "fixtures", "media")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	audio := filepath.Join(root, "speech.flac")
	video := filepath.Join(root, "sintel-dialogue.mkv")
	audioSubtitles := filepath.Join(root, "speech.srt")
	videoSubtitles := filepath.Join(root, "sintel.srt")
	duplicate := filepath.Join(b.Workspace.Root, "qualification-renamed.flac")
	original, err := os.ReadFile(audio)
	if err != nil {
		return err
	}
	if err := os.WriteFile(duplicate, original, 0600); err != nil {
		return err
	}
	originalHash := sha256.Sum256(original)
	fixtures := map[string]any{"audio_path": audio, "video_path": video, "subtitle_path": audioSubtitles,
		"fixture_directory": root, "original_sha256": hex.EncodeToString(originalHash[:]), "original_size": len(original)}
	call := func(operation, item string, data any) contracts.Response {
		var raw json.RawMessage
		if data != nil {
			raw, _ = json.Marshal(data)
		}
		response := b.Operate(contracts.Request{Operation: operation, ItemID: item, Data: raw})
		if response.Error != nil {
			copy := *response.Error
			copy.Message = fmt.Sprintf("%s: %s", operation, copy.Message)
			response.Error = &copy
		}
		return response
	}
	input := library.ImportRequest{Kind: "import-manifest", Version: contracts.Version, Items: []library.Item{
		{Source: audio, Subtitle: audioSubtitles, Title: "Qualification audio", NewEntry: true},
		{Source: video, Subtitle: videoSubtitles, Title: "Qualification video", NewEntry: true},
		{Source: duplicate},
	}}
	admission := call("media.import", "", input)
	if admission.Error != nil {
		return admission.Error
	}
	raw, _ := json.Marshal(admission.Result)
	var queued struct {
		ID string `json:"work_id"`
	}
	if json.Unmarshal(raw, &queued) != nil || !contracts.ValidID(queued.ID) {
		return contracts.Fail("invalid_request")
	}
	deadline := time.Now().Add(qualificationtiming.Duration("admission_seconds"))
	for {
		work := call("work.show", queued.ID, nil)
		if work.Error != nil {
			return work.Error
		}
		raw, _ = json.Marshal(work.Result)
		var state struct {
			State string `json:"state"`
		}
		json.Unmarshal(raw, &state)
		if state.State == "succeeded" {
			break
		}
		if state.State == "failed" || time.Now().After(deadline) {
			return contracts.Fail("operation_failed")
		}
		time.Sleep(100 * time.Millisecond)
	}
	result := call("work.results", queued.ID, nil)
	if result.Error != nil {
		return result.Error
	}
	raw, _ = json.Marshal(result.Result)
	var imported struct {
		Items []library.ItemResult `json:"items"`
	}
	if json.Unmarshal(raw, &imported) != nil || len(imported.Items) != 3 || !contracts.ValidID(imported.Items[0].MediaID) || !contracts.ValidID(imported.Items[1].MediaID) ||
		imported.Items[0].MediaID == imported.Items[1].MediaID || imported.Items[0].MediaID != imported.Items[2].MediaID {
		return contracts.Fail("operation_failed")
	}
	audioID := imported.Items[0].MediaID
	videoID := imported.Items[1].MediaID
	for _, id := range []string{audioID, videoID} {
		assembled := call("recordings.assemble", id, app.AssemblyInput{SubtitleFormat: "srt", Turns: []processing.Turn{{Label: "qualification voice", StartUS: 0, EndUS: 3_000_000}}})
		if assembled.Error != nil {
			return assembled.Error
		}
	}
	current := call("recordings.show", audioID, nil)
	if current.Error != nil {
		return current.Error
	}
	raw, _ = json.Marshal(current.Result)
	var show struct {
		Recording struct {
			Revision int64  `json:"revision"`
			Digest   string `json:"document_digest"`
			Document struct {
				Cues []struct {
					Speakers []struct {
						ID string `json:"speaker_id"`
					} `json:"speaker_attributions"`
				} `json:"cues"`
			} `json:"document"`
		} `json:"recording"`
	}
	if json.Unmarshal(raw, &show) != nil || len(show.Recording.Document.Cues) == 0 || len(show.Recording.Document.Cues[0].Speakers) != 1 {
		return contracts.Fail("operation_failed")
	}
	speakerID := contracts.ID()
	speaker := call("speakers.set", speakerID, map[string]any{"expected_revision": 0, "speaker": map[string]any{"id": speakerID, "name": "Qualification narrator", "state": "active"}, "aliases": []any{}})
	if speaker.Error != nil {
		return speaker.Error
	}
	biography := call("speakers.biography-import", speakerID, map[string]any{
		"expected_revision": 0, "source_namespace": "qualification", "source_id": "saved-narrator",
		"biography": json.RawMessage(`{
			"canonical_name":"Qualification narrator","aliases":["Archived narrator"],
			"summary":"Saved café biography","roles":["Narrator"],"updated_at":"2026-12-06T12:00:00Z",
			"field_authority":{"canonical_name":"human","aliases":"human","summary":"human","roles":"machine"},
			"facts":[{"id":"qualification-fact","category":"role","text":"Narrated a generated fixture",
				"related_person":null,"scope":"general","dates":null,"authority":"human","method":"fixture notes",
				"verification":"human_supplied","active":true,"evidence":[{"source_id":"qualification-source","quote":"Generated narration"}]}],
			"sources":[{"id":"qualification-source","url":"local:fixture notes","title":"Qualification notes","kind":"owner",
				"retrieved_at":null,"content_sha256":null,"excerpts":["Generated narration"]}]
		}`),
	})
	if biography.Error != nil {
		return biography.Error
	}
	matched := call("recordings.map-speaker", audioID, map[string]any{"revision": show.Recording.Revision, "mapping_revision": 0, "document_digest": show.Recording.Digest,
		"local_speaker_id": show.Recording.Document.Cues[0].Speakers[0].ID, "speaker_id": speakerID})
	if matched.Error != nil {
		return matched.Error
	}
	cfg := assistance.DefaultConfig()
	cfg.Enabled = true
	cfg.Endpoint = "http://127.0.0.1:1/fixture"
	cfg.Model = "qualification-no-inference"
	configured := call("query.assistance-set", "", map[string]any{"expected_revision": 0, "configuration": cfg})
	if configured.Error != nil {
		return configured.Error
	}
	processingID := contracts.ID()
	// The native smoke can follow a durable processing outcome even in CI.
	// This fixture election has no engine and reaches no non-loopback route.
	stage := map[string]any{"adapter": "insonic-http", "contract_version": "1", "mode": "hosted",
		"endpoint": "http://127.0.0.1:1/fixture", "remote_model": "qualification-no-inference", "capabilities": []string{"transcription", "diarization"}}
	processingPreset := call("pipelines.set", processingID, map[string]any{"expected_revision": 0, "pipeline": map[string]any{
		"id": processingID, "name": "Qualification processing job", "preset": "connected",
		"configuration": map[string]any{"recognition": stage, "diarization": stage},
	}})
	if processingPreset.Error != nil {
		return processingPreset.Error
	}
	fixtures["audio_id"] = audioID
	fixtures["video_id"] = videoID
	fixtures["find_speaker_id"] = speakerID
	fixtures["processing_pipeline_id"] = processingID
	modelManifest := qualificationModelManifest()
	fixtures["model_manifest"] = modelManifest
	fixtures["model_id"] = models.InstallationID(modelManifest)
	fixtures["model_catalog_url"] = qualificationModels.server.URL + "/catalog"
	b.mu.Lock()
	b.qualification = fixtures
	b.qualificationProgress = newQualificationProgress("gui", os.Stderr, time.Now)
	b.mu.Unlock()
	return nil
}

// RestoreWebviewQualification runs maintenance after the seed runtime exits.
// The hidden WebView opens the recovered library with the installed bridge.
func RestoreWebviewQualification(ctx context.Context, b *Bridge, directory string) (*workspace.Workspace, error) {
	source := b.Workspace
	bundle := filepath.Join(directory, "bundle")
	store, err := catalog.OpenWorkspace(ctx, source, nil, false)
	if err != nil {
		return nil, err
	}
	manifest, err := backup.Create(ctx, source, store, nil, backup.CreateOptions{ID: contracts.ID(), Directory: bundle, Mode: "self-contained"})
	store.Close()
	if err != nil {
		return nil, err
	}
	target, err := workspace.Init(filepath.Join(directory, "restored"), "Restored WebView qualification")
	if err != nil {
		return nil, err
	}
	restored, err := backup.RestoreWorkspace(ctx, target, nil, bundle)
	if err != nil {
		return nil, err
	}
	if restored.Digest != manifest.Digest || restored.Dependency != "none" {
		return nil, contracts.Fail("operation_failed")
	}
	if err := ConfigureQualificationTools(target); err != nil {
		return nil, err
	}
	if err := addQualificationLegacy(ctx, target); err != nil {
		return nil, err
	}
	interruptedID, err := addQualificationInterruptedJob(ctx, target)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.Workspace = target
	b.qualification["restored_fixture"] = true
	b.qualification["interrupted_job_id"] = interruptedID
	b.qualification["original_output"] = filepath.Join(directory, "exported-original.flac")
	b.mu.Unlock()
	return target, nil
}

func addQualificationInterruptedJob(ctx context.Context, target *workspace.Workspace) (string, error) {
	store, err := catalog.OpenWorkspace(ctx, target, nil, false)
	if err != nil {
		return "", err
	}
	defer store.Close()
	// Supplied assembly cannot auto-resume without the original transient turns.
	work, err := store.EnqueueWork(ctx, contracts.ID(), "recordings.assemble", json.RawMessage(`{}`))
	if err != nil {
		return "", err
	}
	owner := contracts.ID()
	if _, err := store.ClaimWork(ctx, work.ID, owner, qualificationtiming.Duration("durable_work_seconds")); err != nil {
		return "", err
	}
	if err := store.InterruptOwner(ctx, owner); err != nil {
		return "", err
	}
	return work.ID, nil
}

// Only this intentionally old-shaped entry lacks retained original evidence.
// It is added to the owned restore after the self-contained copy is verified.
func addQualificationLegacy(ctx context.Context, target *workspace.Workspace) error {
	store, err := catalog.OpenWorkspace(ctx, target, nil, false)
	if err != nil {
		return err
	}
	defer store.Close()
	work, err := store.EnqueueWork(ctx, contracts.ID(), "media.import", json.RawMessage(`{"source":"legacy-fixture"}`))
	if err != nil {
		return err
	}
	ttl := qualificationtiming.Duration("durable_work_seconds")
	claim, err := store.ClaimWork(ctx, work.ID, contracts.ID(), ttl)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte("legacy fixture media"))
	_, err = store.CommitLibrary(ctx, claim, catalog.LibraryEntry{
		ID: contracts.ID(), AssetID: contracts.ID(), Title: "Qualification legacy", Class: "audio", Mode: "reference",
		SourceLocator: "legacy-fixture.flac", Digest: hex.EncodeToString(digest[:]), Size: 20, Facts: json.RawMessage(`{}`),
		Metadata: json.RawMessage(`{"capture_state":"failed"}`), Dates: json.RawMessage(`[]`), ReportPublicationIDs: json.RawMessage(`[]`),
	})
	if err != nil {
		return err
	}
	_, err = store.CheckpointWork(ctx, claim, "fixture", "succeeded", json.RawMessage(`{}`), ttl)
	return err
}
