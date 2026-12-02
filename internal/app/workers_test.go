// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/library"
	"github.com/shruggietech/insonic/internal/models"
	"github.com/shruggietech/insonic/internal/processing"
	"github.com/shruggietech/insonic/internal/subtitles"
	"github.com/shruggietech/insonic/internal/workers"
	"github.com/shruggietech/insonic/internal/workspace"
	"github.com/shruggietech/insonic/schemas"
)

func workerToolsFixture(t *testing.T, a *App) ProcessingTools {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fixture-tool")
	os.WriteFile(p, []byte("fixture"), 0700)
	pin, _ := workers.Hash(context.Background(), p)
	c := ProcessingTools{Kind: "processing-tools", Version: contracts.Version, Cueson: subtitles.Tool{Executable: p, ExecutableSHA256: pin.SHA256}, Processing: processing.Config{Worker: pin, FFmpeg: library.Tool{Path: p, SHA256: pin.SHA256, Version: "fixture"}}}
	b, _ := json.Marshal(c)
	os.WriteFile(filepath.Join(a.Workspace.Control, "processing-tools.json"), b, 0600)
	return c
}
func TestWorkerReadinessDoesNotPromoteMediaToolsToInference(t *testing.T) {
	a := configuredApp(t)
	workerToolsFixture(t, a)
	got, e := a.processingReadiness(context.Background(), ReadinessInput{})
	if e != nil {
		t.Fatal(e)
	}
	if len(got.Tasks) != 5 || got.Tasks["transcription"].Usable || got.Tasks["diarization"].Usable || got.Tasks["training"].Usable || !got.Tasks["existing_subtitles"].Usable {
		t.Fatal(got)
	}
}

func TestWorkerReadinessDistinguishesUnprobedS3FromUnavailableStorage(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	for _, test := range []struct {
		name, adapter, authentication, prerequisite, task string
		available                                         bool
	}{
		{name: "filesystem", adapter: "filesystem", prerequisite: "available", task: "prerequisites_available", available: true},
		{name: "configured S3", adapter: "s3", authentication: "anonymous", prerequisite: "configured_not_probed", task: "unknown"},
		{name: "unavailable S3", adapter: "s3", authentication: "credential", prerequisite: "unavailable", task: "needs_attention"},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, err := workspace.Init(t.TempDir(), "readiness fixture")
			if err != nil {
				t.Fatal(err)
			}
			if test.adapter == "s3" {
				profile := &w.Config.Profiles.Storage
				profile.Adapter = "s3"
				profile.Configuration = map[string]any{"endpoint": server.URL, "bucket": "fixture", "region": "us-east-1", "addressing_style": "path", "authentication": test.authentication}
				if test.authentication == "credential" {
					profile.Configuration["credential_id"] = contracts.ID()
				}
			}
			a, err := NewWithSecrets(w, &previewSecrets{state: "missing"})
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			workerToolsFixture(t, a)
			id := contracts.ID()
			definition := localDefinition()
			definition["answer_synthesis"] = map[string]any{"provider": map[string]any{
				"enabled": true, "adapter": "ollama", "contract_version": "1", "route": "local", "endpoint": server.URL, "model": "fixture",
			}}
			configuredResult(t, realRequest(a, "pipelines.set", id, map[string]any{"expected_revision": 0, "pipeline": map[string]any{
				"id": id, "name": "Readiness fixture", "preset": "local", "configuration": definition,
			}}))
			response := realRequest(a, "processing.readiness", "", ReadinessInput{PipelineID: id})
			if response.Error != nil {
				t.Fatal(response.Error)
			}
			got := response.Result.(Readiness)
			subtitles := got.Tasks["existing_subtitles"]
			storage := subtitles.Prerequisites[1]
			if subtitles.State != test.task || storage.Name != "storage" || storage.State != test.prerequisite || storage.Available != test.available {
				t.Fatal(subtitles)
			}
			if test.prerequisite == "configured_not_probed" && !strings.Contains(storage.Correction, "bucket access was not probed") {
				t.Fatalf("configured S3 needs explanatory guidance: %s", storage.Correction)
			}
			answer := got.Tasks["answer-synthesis"]
			if answer.State != "unknown" || answer.Usable || answer.Prerequisites[0].State != "configured_not_probed" {
				t.Fatal(answer)
			}
		})
	}
	if n := requests.Load(); n != 0 {
		t.Fatalf("readiness made %d requests to storage or the answer provider", n)
	}
}

func TestReusePlanUsesReceiptBudgetInsteadOfManagedInstallationMinimum(t *testing.T) {
	a := configuredApp(t)
	tools := workerToolsFixture(t, a)
	raw, _ := json.Marshal(workers.Election{Role: "recognition", Mode: "reuse", PythonPath: tools.Processing.Worker.Path})
	out, e := a.workerDispatch(a.ctx, contracts.Request{Operation: "workers.plan", Data: raw})
	if e != nil {
		t.Fatal(e)
	}
	plan := out.(map[string]any)
	if plan["required_space_bytes"] != workers.ReuseSpaceBytes || plan["download_bytes"] != 0 {
		t.Fatal("managed capacity applied to reuse", plan)
	}
}

func TestOfflinePlanSeparatesNetworkFromDeclaredLocalBytes(t *testing.T) {
	a := configuredApp(t)
	workerToolsFixture(t, a)
	p, _ := workers.Selected("recognition")
	raw, _ := json.Marshal(workers.Election{Role: "recognition", Mode: "managed", OfflineAssets: t.TempDir()})
	out, e := a.workerDispatch(a.ctx, contracts.Request{Operation: "workers.plan", Data: raw})
	if e != nil {
		t.Fatal(e)
	}
	plan := out.(map[string]any)
	if plan["download_bytes"] != 0 || plan["profile_download_bytes"] != p.DownloadBytes {
		t.Fatalf("untruthful transfer: %v nominal: %v", plan["download_bytes"], plan["profile_download_bytes"])
	}
	local, ok := plan["local_assets"].(workers.LocalAssets)
	if !ok || local.RequiredBytes != p.DownloadBytes || local.VerifiedBytes != 0 || local.MissingBytes != p.DownloadBytes || len(local.Failures) != len(p.Wheels)+2 {
		t.Fatal(local)
	}
}

type previewSecrets struct {
	state       string
	value       []byte
	resolves    int
	statusError error
}

func (s *previewSecrets) Status(context.Context, string) (string, error) {
	if s.state == "available" {
		return "configured", s.statusError
	}
	return s.state, s.statusError
}
func (s *previewSecrets) Resolve(context.Context, string) ([]byte, error) {
	s.resolves++
	if s.state != "available" {
		return nil, contracts.Fail("unavailable")
	}
	return s.value, nil
}

func TestGatedPreviewChecksLocalResolutionAndClearsBytes(t *testing.T) {
	a := configuredApp(t)
	for _, state := range []string{"missing", "locked", "rejected", "unavailable", "available"} {
		t.Run(state, func(t *testing.T) {
			provider := &previewSecrets{state: state, value: []byte("fixture-secret")}
			a.secrets = provider
			raw, _ := json.Marshal(defaultModelInput{Choice: "community-1", CredentialID: contracts.ID()})
			out, e := a.defaultModelPrepare(a.ctx, contracts.Request{Data: raw})
			if e != nil {
				t.Fatal(e)
			}
			view := out.(map[string]any)
			if view["access_ready"] != (state == "available") || view["credential_state"] != state || view["upstream_authorization"] != "not_checked" {
				t.Fatal(view)
			}
			if state == "available" {
				if provider.resolves != 1 {
					t.Fatal("reference was not deduplicated", provider.resolves)
				}
				for _, b := range provider.value {
					if b != 0 {
						t.Fatal("resolved bytes retained")
					}
				}
			}
		})
	}
	a.secrets = &previewSecrets{state: "available"}
	raw, _ := json.Marshal(defaultModelInput{Choice: "community-1", CredentialID: contracts.ID()})
	out, e := a.defaultModelPrepare(a.ctx, contracts.Request{Data: raw})
	if e != nil || out.(map[string]any)["access_ready"] != false {
		t.Fatal("empty indexed credential treated as resolvable", out, e)
	}
	a.secrets = &previewSecrets{state: "missing", statusError: contracts.Fail("unavailable")}
	out, e = a.defaultModelPrepare(a.ctx, contracts.Request{Data: raw})
	if e != nil || out.(map[string]any)["credential_state"] != "unavailable" {
		t.Fatal("failed status probe invented a missing reference", e)
	}
}

func TestGatedAcquisitionFailureUsesTheSharedResponseContract(t *testing.T) {
	a := configuredApp(t)
	raw, _ := json.Marshal(defaultModelInput{Choice: "community-1", Acquire: true})
	out, e := a.defaultModelPrepare(a.ctx, contracts.Request{Data: raw})
	if e == nil || contracts.SafeError(e).Reason != "model_access_required" {
		t.Fatal("lost generated access prerequisite", e)
	}
	response, _ := json.Marshal(contracts.Response{Kind: "runtime-response", Version: contracts.Version, Result: out, Error: e.(*contracts.Error)})
	if err := schemas.ValidateResponse(response); err != nil {
		t.Fatal("gated rejection differs from the release schema", err)
	}
}
func TestWorkerSetupRevisionConflictAndCancellationPreserveSettings(t *testing.T) {
	a := configuredApp(t)
	tools := workerToolsFixture(t, a)
	path := filepath.Join(a.Workspace.Control, "processing-tools.json")
	before, _ := os.ReadFile(path)
	p, _ := workers.Selected("recognition")
	payload := workerPayload{Election: workers.Election{Role: "recognition", Mode: "reuse", PythonPath: tools.Processing.Worker.Path, ExpectedRevision: strings.Repeat("0", 64), ProfileDigest: p.Digest()}, Tools: tools}
	raw, _ := json.Marshal(payload)
	w, e := a.Catalog.EnqueueWork(a.ctx, contracts.ID(), "workers.setup", raw)
	if e != nil {
		t.Fatal(e)
	}
	w, e = a.Catalog.ClaimWork(a.ctx, w.ID, a.Session, time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	receipt := workers.Receipt{Kind: "worker-environment", Version: contracts.Version, ProfileDigest: p.Digest(), Inspection: workers.Inspection{Role: "recognition", Python: tools.Processing.Worker, Compatible: true, EngineAvailable: true, Files: []library.PinnedFile{tools.Processing.Worker}}}
	body, _ := json.Marshal(receipt)
	rp := filepath.Join(t.TempDir(), "receipt.json")
	os.WriteFile(rp, body, 0600)
	receiptPin, _ := workers.Hash(context.Background(), rp)
	prepared := workers.Prepared{Python: tools.Processing.Worker, Receipt: receiptPin}
	if _, e = a.publishWorkerSetup(context.Background(), w, payload, prepared); e == nil {
		t.Fatal("stale settings replaced")
	}
	payload.Election.ExpectedRevision = settingRevision(before)
	if _, e = a.Catalog.CancelWork(a.ctx, contracts.ID(), w.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.publishWorkerSetup(context.Background(), w, payload, prepared); e == nil {
		t.Fatal("cancelled claim published")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("accepted settings changed")
	}
}
func TestDefaultModelPreviewIsReadOnlyAndNamesStorage(t *testing.T) {
	a := configuredApp(t)
	raw, _ := json.Marshal(defaultModelInput{Choice: "whisper-tiny"})
	out, e := a.defaultModelPrepare(context.Background(), contracts.Request{Data: raw})
	if e != nil {
		t.Fatal(e)
	}
	view := out.(map[string]any)
	if view["total_bytes"] != int64(78203619) || view["destination"] == nil {
		t.Fatal(view)
	}
	all, e := a.Catalog.Works(a.ctx)
	if e != nil || len(all) != 0 {
		t.Fatal("preview acquired work", all, e)
	}
}

func TestModelCapacityCombinesSharedVolumePeak(t *testing.T) {
	for _, v := range []struct {
		scratch, download, storage int64
		shared                     bool
		control, destination       int64
	}{
		{100, 100, 100, true, 300, 300},
		{100, 100, 100, false, 200, 100},
		{80, 0, 100, true, 180, 180},
		{0, 0, 0, true, 0, 0},
	} {
		control, destination := modelCapacityBudget(v.scratch, v.download, v.storage, v.shared)
		if control != v.control || destination != v.destination {
			t.Fatal(v, control, destination)
		}
	}
}

func TestGatedModelWithoutReferenceRejectsBeforeEnqueueButAllowsPreview(t *testing.T) {
	a := configuredApp(t)
	preview, _ := json.Marshal(defaultModelInput{Choice: "community-1"})
	view, e := a.defaultModelPrepare(a.ctx, contracts.Request{Data: preview})
	if e != nil || view.(map[string]any)["access_ready"] != false {
		t.Fatal(view, e)
	}
	input, _ := json.Marshal(defaultModelInput{Choice: "community-1", Acquire: true})
	_, e = a.defaultModelPrepare(a.ctx, contracts.Request{Data: input})
	if typed, ok := e.(*contracts.Error); !ok || typed.Reason != "model_access_required" {
		t.Fatal("missing reference was enqueued", e)
	}
	all, e := a.Catalog.Works(a.ctx)
	if e != nil || len(all) != 0 {
		t.Fatal("failed prerequisite created work", all, e)
	}
}

func TestManagedSetupReusesVerifiedEnvironmentAndReplaysAfterPublication(t *testing.T) {
	a := configuredApp(t)
	tools := workerToolsFixture(t, a)
	p, _ := workers.Selected("recognition")
	r := workers.Receipt{Kind: "worker-environment", Version: contracts.Version, Mode: "managed", ProfileDigest: p.Digest(), Inspection: workers.Inspection{Role: "recognition", Python: tools.Processing.Worker, PythonVersion: p.Python, Packages: p.Engines, Compatible: true, EngineAvailable: true, Files: []library.PinnedFile{tools.Processing.Worker}}}
	b, _ := json.Marshal(r)
	receiptPath := filepath.Join(t.TempDir(), "environment.json")
	os.WriteFile(receiptPath, b, 0600)
	pin, _ := workers.Hash(a.ctx, receiptPath)
	tools.Processing.RecognitionPython = tools.Processing.Worker
	tools.Processing.RecognitionEnvironment = pin
	b, _ = json.Marshal(tools)
	settingsPath := filepath.Join(a.Workspace.Control, "processing-tools.json")
	os.WriteFile(settingsPath, b, 0600)
	election := workers.Election{Role: "recognition", Mode: "managed", ProfileDigest: p.Digest(), ExpectedRevision: settingRevision(b)}
	payload := workerPayload{Election: election, Tools: tools}
	raw, _ := json.Marshal(payload)
	a.workMu.Lock()
	w, e := a.Catalog.EnqueueWork(a.ctx, contracts.ID(), "workers.setup", raw)
	if e == nil {
		w, e = a.Catalog.ClaimWork(a.ctx, w.ID, a.Session, time.Minute)
	}
	a.workMu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.executeWorkerSetup(a.ctx, w); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(a.Workspace.Control, "workers")); !os.IsNotExist(e) {
		t.Fatal("unchanged accepted environment was reinstalled")
	}
	input, _ := json.Marshal(election)
	view, e := a.workerDispatch(a.ctx, contracts.Request{Operation: "workers.setup", RequestID: w.ID, Data: input})
	if e != nil || view.(map[string]any)["state"] != "succeeded" {
		t.Fatal("completed setup replay lost its original election", view, e)
	}
}

func TestDefaultPreviewRetainsProtectedReferenceAndFirstDestination(t *testing.T) {
	a := configuredApp(t)
	choice, _ := models.Default("community-1", contracts.ID())
	destination := a.Workspace.Config.Profiles.Storage
	raw, _ := json.Marshal(models.Request{Manifest: choice.Manifest, Destination: &destination})
	a.workMu.Lock()
	defer a.workMu.Unlock()
	_, e := a.Catalog.EnqueueWork(a.ctx, models.AcquisitionID(a.Workspace.Config.WorkspaceID, choice.Manifest), "models.acquire", raw)
	if e != nil {
		t.Fatal(e)
	}
	a.Workspace.Config.Profiles.Storage.ID = contracts.ID()
	input, _ := json.Marshal(defaultModelInput{Choice: "community-1"})
	out, e := a.defaultModelPrepare(a.ctx, contracts.Request{Data: input})
	if e != nil {
		t.Fatal(e)
	}
	view := out.(map[string]any)
	got := view["choice"].(models.Choice)
	if got.Manifest.Digest() != choice.Manifest.Digest() || view["destination"].(workspace.Profile).ID != destination.ID || view["destination_frozen"] != true {
		t.Fatal(view)
	}
}
func TestDefaultPreviewReusesRegisteredCredentialIdentity(t *testing.T) {
	a := configuredApp(t)
	c, _ := models.Default("community-1", contracts.ID())
	raw, _ := json.Marshal(c.Manifest)
	a.workMu.Lock()
	defer a.workMu.Unlock()
	w, e := a.Catalog.EnqueueWork(a.ctx, contracts.ID(), "models.register", []byte("{}"))
	if e == nil {
		w, e = a.Catalog.ClaimWork(a.ctx, w.ID, a.Session, time.Minute)
	}
	if e != nil {
		t.Fatal(e)
	}
	_, e = a.Catalog.CommitBaseModel(a.ctx, w, catalog.BaseModelInstall{ID: models.InstallationID(c.Manifest), Name: c.Manifest.Name, Version: c.Manifest.ModelVersion, Digest: c.Manifest.Digest(), Manifest: raw, PublicationIDs: []byte("[]"), State: "registered"})
	if e != nil {
		t.Fatal(e)
	}
	input, _ := json.Marshal(defaultModelInput{Choice: "community-1"})
	out, e := a.defaultModelPrepare(a.ctx, contracts.Request{Data: input})
	if e != nil || out.(map[string]any)["manifest_digest"] != c.Manifest.Digest() {
		t.Fatal(out, e)
	}
}

func TestWorkerInspectionUsesOnlyImplicitConfiguredReceipt(t *testing.T) {
	a := configuredApp(t)
	selected := workerToolsFixture(t, a)
	selected.Processing.RecognitionPython = selected.Processing.Worker
	selected.Processing.DiarizationPython = selected.Processing.Worker
	receiptPath := filepath.Join(t.TempDir(), "invalid-receipt.json")
	if err := os.WriteFile(receiptPath, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	receipt, err := workers.Hash(context.Background(), receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	selected.Processing.DiarizationEnvironment = receipt
	receipt.SHA256 = strings.Repeat("0", 64)
	selected.Processing.RecognitionEnvironment = receipt
	raw, _ := json.Marshal(selected)
	if err = os.WriteFile(filepath.Join(a.Workspace.Control, "processing-tools.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ role, failure string }{{"recognition", "checksum_mismatch"}, {"diarization", "invalid_request"}} {
		for _, explicit := range []bool{false, true} {
			input := map[string]string{"role": row.role}
			if explicit {
				input["python_path"] = selected.Processing.Worker.Path
			}
			raw, _ = json.Marshal(input)
			result, err := a.workerDispatch(context.Background(), contracts.Request{Operation: "workers.inspect", Data: raw})
			if err != nil {
				t.Fatal(err)
			}
			inspection := result.(workers.Inspection)
			if inspection.Probe == nil {
				t.Fatal("missing inspection evidence")
			}
			if explicit && inspection.Probe.Stage == "receipt_verification" {
				t.Fatal("explicit discovery inherited a configured receipt")
			}
			if !explicit && (inspection.Probe.Stage != "receipt_verification" || inspection.Error != row.failure) {
				t.Fatalf("%s default inspection lost its receipt: %+v", row.role, inspection)
			}
		}
	}
}
