// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/shruggietech/insonic/internal/contracts"
	"reflect"
	"strings"
)

// Table metadata is compiled from typed records, never accepted from callers.
type domainTable struct {
	name, field, primary, checks string
	foreign                      []string
}

var domains = []domainTable{
	{"model_alias", "ModelAliases", "id", "CHECK(revision>0 AND state IN ('active','deleted')), UNIQUE(workspace_id,name)", nil},
	{"model_source", "ModelSources", "id", "CHECK(revision>0 AND state IN ('active','deleted')), UNIQUE(workspace_id,name)", nil},
	{"profile_revision", "Profiles", "id,revision", "CHECK (revision>0), CHECK (role IN ('storage','catalog','graph'))", nil},
	{"artifact", "Artifacts", "id", "CHECK (size>=0 AND length(digest)=64)", nil},
	{"artifact_location", "Locations", "id", "CHECK (profile_revision>0), CHECK (state IN ('available','missing','retired','pending'))", []string{"artifact_id:artifact:id", "profile_id,profile_revision:profile_revision:id,revision"}},
	{"media_entry", "Media", "id", "", nil},
	{"media_asset", "Assets", "id", "CHECK (duration_us>=0)", []string{"artifact_id:artifact:id"}},
	{"media_entry_asset", "MediaAssets", "id", "", []string{"media_id:media_entry:id", "asset_id:media_asset:id"}},
	{"metadata_snapshot", "Metadata", "id", "CHECK (state IN ('captured','no-embedded-metadata','partial','unsupported','failed'))", []string{"asset_id:media_asset:id", "report_artifact_id:artifact:id"}},
	{"metadata_observation", "Observations", "id", "CHECK (instance>=0)", []string{"snapshot_id:metadata_snapshot:id"}},
	{"date_observation", "Dates", "id", "", []string{"media_id:media_entry:id", "observation_id:metadata_observation:id"}},
	{"date_selection", "DateSelections", "id", "CHECK (revision>0), UNIQUE (workspace_id,media_id,revision)", []string{"media_id:media_entry:id", "date_id:date_observation:id"}},
	{"speaker", "Speakers", "id", "", nil},
	{"speaker_alias", "Aliases", "id", "CHECK(state IN ('active','inactive'))", []string{"speaker_id:speaker:id"}},
	{"speaker_biography", "SpeakerBiographies", "id", "CHECK(revision>0), UNIQUE(workspace_id,source_namespace,source_id)", []string{"id:speaker:id"}},
	{"context_term", "Terms", "id", "CHECK(revision>0 AND state IN ('active','inactive'))", []string{"speaker_id:speaker:id", "alias_id:speaker_alias:id"}},
	{"current_pipeline", "Pipelines", "id", "CHECK(revision>0 AND preset IN ('local','connected','custom'))", nil},
	{"library_entry", "Library", "id", "CHECK (revision>0 AND size>=0), CHECK (duration_us IS NULL OR duration_us>=0), CHECK (mode IN ('copy','reference'))", []string{"id:media_entry:id", "asset_id:media_asset:id"}},
	{"original_occurrence", "OriginalOccurrences", "id", "", []string{"media_id:library_entry:id"}},
	{"recording_roster", "Rosters", "id", "CHECK (revision>0)", []string{"id:library_entry:id"}},
	{"roster_member", "RosterMembers", "id", "CHECK (revision>0), UNIQUE (workspace_id,recording_id,speaker_id)", []string{"recording_id:recording_roster:id", "speaker_id:speaker:id"}},
	{"current_recording", "Recordings", "id", "CHECK (revision>0 AND source_revision>0), CHECK (state IN ('ready','no-speech','no-timed-subtitles','untranscribed'))", []string{"id:library_entry:id"}},
	{"speaker_segment", "Segments", "id,revision", "CHECK (revision>0 AND length(document_digest)=64 AND length(cue_id)>0)", []string{"recording_id:current_recording:id", "clip_artifact_id:artifact:id"}},
	{"training_dataset", "Datasets", "id", "CHECK (state IN ('current','invalidated'))", []string{"speaker_id:speaker:id", "manifest_artifact_id:artifact:id"}},
	{"dataset_member", "Members", "id", "CHECK (ordinal>=0 AND segment_revision>0), UNIQUE (workspace_id,dataset_id,ordinal)", []string{"dataset_id:training_dataset:id", "segment_id,segment_revision:speaker_segment:id,revision"}},
	{"training_run", "Runs", "id", "CHECK (state IN ('current','invalidated'))", []string{"dataset_id:training_dataset:id", "speaker_id:speaker:id", "preparation_artifact_id:artifact:id"}},
	{"speaker_model", "Models", "id", "", []string{"speaker_id:speaker:id"}},
	{"model_version", "Versions", "id", "CHECK (state IN ('current','invalidated'))", []string{"model_id:speaker_model:id", "run_id:training_run:id", "dataset_id:training_dataset:id", "manifest_artifact_id:artifact:id"}},
	{"model_artifact", "ModelArtifacts", "id", "", []string{"version_id:model_version:id", "artifact_id:artifact:id"}},
	{"model_association", "ModelAssociations", "id", "CHECK (revision>0), UNIQUE (workspace_id,model_id,speaker_id,revision)", []string{"model_id:speaker_model:id", "speaker_id:speaker:id"}},
	{"base_model_install", "BaseModels", "id", "CHECK (revision>0), CHECK (state IN ('registered','available'))", nil},
	{"work_operation", "Works", "id", "CHECK (generation>=0), CHECK (state IN ('pending','running','succeeded','failed','cancelled','interrupted'))", nil},
	{"library_cleanup", "Cleanups", "id", "CHECK (state IN ('pending','done'))", nil},
	{"speaker_mapping", "SpeakerMappings", "id", "CHECK (revision>0), UNIQUE (workspace_id,recording_id,local_speaker_id)", []string{"recording_id:current_recording:id", "speaker_id:speaker:id"}},
	{"current_extraction", "Extractions", "id", "CHECK(revision>0 AND recording_revision>0 AND length(document_digest)=64)", []string{"id:current_recording:id"}},
	{"extraction_chunk_checkpoint", "ExtractionCheckpoints", "id", "CHECK(chunk_index>=0 AND chunk_total>chunk_index AND attempts>0 AND generation>0 AND state IN ('reserved','accepted','limited')), UNIQUE(workspace_id,work_id,chunk_index)", []string{"work_id:work_operation:id"}},
	{"current_speaker_discovery", "Discoveries", "id", "CHECK(revision>0 AND recording_revision>0 AND max_cues BETWEEN 1 AND 500 AND length(source_epoch)=64 AND length(document_digest)=64)", []string{"id:current_recording:id", "work_id:work_operation:id"}},
	{"saved_query", "SavedQueries", "id,revision", "CHECK(revision>0)", nil},
	{"graph_layout", "Layouts", "id", "CHECK(revision>0)", nil},
	{"speaker_output", "SpeakerOutputs", "id", "", []string{"id:model_version:id", "model_id:speaker_model:id", "speaker_id:speaker:id", "dataset_id:training_dataset:id", "work_id:work_operation:id"}},
	{"speaker_profile", "SpeakerProfiles", "id", "CHECK(revision>0 AND state IN ('active','cleared'))", []string{"id:speaker:id"}},
	{"speaker_checkpoint", "SpeakerCheckpoints", "id", "CHECK(attempt>0 AND step>=0)", []string{"work_id:work_operation:id"}},
	{"processing_plan", "ProcessingPlans", "id", "CHECK(attempt>0 AND source_revision>0 AND expected_revision>=0 AND state IN ('active','completed','invalidated')), UNIQUE(workspace_id,work_id)", []string{"work_id:work_operation:id", "media_id:library_entry:id"}},
	{"processing_window_checkpoint", "ProcessingCheckpoints", "id", "CHECK(attempt>0 AND output_size>0 AND state IN ('ready','retired') AND stage IN ('combined','recognition','diarization')), UNIQUE(workspace_id,plan_id,window_id,stage)", []string{"plan_id:processing_plan:id", "work_id:work_operation:id"}},
}

type column struct {
	name string
	typ  reflect.Type
	path []int
}

var instantType = reflect.TypeOf(Instant{})
var rawType = reflect.TypeOf(json.RawMessage{})

func columns(typ reflect.Type) []column {
	var out []column
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		ft := f.Type
		base := ft
		if base.Kind() == reflect.Pointer {
			base = base.Elem()
		}
		if base == instantType {
			out = append(out, column{name + "_iso", reflect.TypeOf(""), []int{i, 0}}, column{name + "_unix_ns", reflect.TypeOf(int64(0)), []int{i, 1}})
		} else {
			out = append(out, column{name, ft, []int{i}})
		}
	}
	return out
}
func (d domainTable) typ() reflect.Type {
	f, _ := reflect.TypeOf(Records{}).FieldByName(d.field)
	return f.Type.Elem()
}
func names(cols []column) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.name
	}
	return out
}
func fieldValue(v reflect.Value, path []int) any {
	for _, i := range path {
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				return nil
			}
			v = v.Elem()
		}
		v = v.Field(i)
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Type() == rawType {
		return string(v.Bytes())
	}
	if v.Kind() == reflect.Bool {
		if v.Bool() {
			return int64(1)
		}
		return int64(0)
	}
	return v.Interface()
}
func (d domainTable) ddl() string {
	parts := []string{"workspace_id TEXT NOT NULL"}
	for _, c := range columns(d.typ()) {
		typ := c.typ
		nullable := typ.Kind() == reflect.Pointer
		if nullable {
			typ = typ.Elem()
		}
		if len(c.path) == 2 && d.typ().Field(c.path[0]).Type.Kind() == reflect.Pointer {
			nullable = true
		}
		sqlType := "TEXT"
		if typ.Kind() == reflect.Int64 || typ.Kind() == reflect.Bool {
			sqlType = "BIGINT"
		}
		null := " NOT NULL"
		if nullable {
			null = ""
		}
		parts = append(parts, c.name+" "+sqlType+null)
	}
	parts = append(parts, "PRIMARY KEY (workspace_id,"+d.primary+")", "FOREIGN KEY (workspace_id) REFERENCES workspace(id)")
	// Profile revisions are referenced by exact revision, not just profile identity.
	for _, fk := range d.foreign {
		v := strings.Split(fk, ":")
		parts = append(parts, "FOREIGN KEY (workspace_id,"+v[0]+") REFERENCES "+v[1]+"(workspace_id,"+v[2]+")")
	}
	if d.checks != "" {
		parts = append(parts, d.checks)
	}
	return "CREATE TABLE IF NOT EXISTS " + d.name + " (" + strings.Join(parts, ",") + ")"
}

const jobDDL = `CREATE TABLE IF NOT EXISTS job (workspace_id TEXT NOT NULL, id TEXT NOT NULL, operation_id TEXT NOT NULL, duration_ms BIGINT NOT NULL CHECK(duration_ms BETWEEN 1 AND 600000), generation BIGINT NOT NULL CHECK(generation>0), state TEXT NOT NULL CHECK(state IN ('running','succeeded','failed','cancelled','interrupted')), PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,operation_id), FOREIGN KEY(workspace_id) REFERENCES workspace(id))`

var operationalDDL = []string{
	`CREATE TABLE IF NOT EXISTS workspace (id TEXT PRIMARY KEY, revision BIGINT NOT NULL CHECK (revision>=0), schema_version BIGINT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS operation_receipt (workspace_id TEXT NOT NULL, id TEXT NOT NULL, digest TEXT NOT NULL, revision BIGINT NOT NULL CHECK (revision>0), result TEXT NOT NULL, PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,revision), FOREIGN KEY(workspace_id) REFERENCES workspace(id))`,
	`CREATE TABLE IF NOT EXISTS setting_revision (workspace_id TEXT NOT NULL, name TEXT NOT NULL, revision BIGINT NOT NULL CHECK (revision>0), value TEXT NOT NULL, PRIMARY KEY(workspace_id,name,revision), FOREIGN KEY(workspace_id) REFERENCES workspace(id))`,
	jobDDL,
	`CREATE TABLE IF NOT EXISTS job_attempt (workspace_id TEXT NOT NULL, id TEXT NOT NULL, job_id TEXT NOT NULL, owner_id TEXT NOT NULL, generation BIGINT NOT NULL CHECK(generation>0), state TEXT NOT NULL CHECK(state IN ('running','succeeded','failed','cancelled','interrupted')), lease_until BIGINT NOT NULL, started_ns BIGINT NOT NULL, ended_ns BIGINT, reason TEXT NOT NULL, PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,job_id,generation), FOREIGN KEY(workspace_id,job_id) REFERENCES job(workspace_id,id))`,
	`CREATE TABLE IF NOT EXISTS workspace_lease (workspace_id TEXT NOT NULL, role TEXT NOT NULL, owner_id TEXT NOT NULL, generation BIGINT NOT NULL CHECK(generation>0), lease_until BIGINT NOT NULL, PRIMARY KEY(workspace_id,role), FOREIGN KEY(workspace_id) REFERENCES workspace(id))`,
	`CREATE TABLE IF NOT EXISTS graph_target (workspace_id TEXT NOT NULL, id TEXT NOT NULL, next_sequence BIGINT NOT NULL CHECK(next_sequence>=0), checkpoint BIGINT NOT NULL CHECK(checkpoint>=0), owner_id TEXT, generation BIGINT NOT NULL CHECK(generation>=0), lease_until BIGINT NOT NULL, PRIMARY KEY(workspace_id,id), FOREIGN KEY(workspace_id) REFERENCES workspace(id))`,
	`CREATE TABLE IF NOT EXISTS graph_event (workspace_id TEXT NOT NULL, target_id TEXT NOT NULL, sequence BIGINT NOT NULL CHECK(sequence>0), predecessor BIGINT NOT NULL CHECK(predecessor>=0), revision BIGINT NOT NULL CHECK(revision>0), operation_id TEXT NOT NULL, document TEXT NOT NULL, digest TEXT NOT NULL, PRIMARY KEY(workspace_id,target_id,sequence), FOREIGN KEY(workspace_id,target_id) REFERENCES graph_target(workspace_id,id), FOREIGN KEY(workspace_id,operation_id) REFERENCES operation_receipt(workspace_id,id))`,
}

func legacyMigrationStatements() []string { return append([]string{}, historicalV1DDL...) }
func historicalV2Statements() []string {
	return append(legacyMigrationStatements(), artifactDDL, artifactIndexDDL)
}
func historicalV2Digest() string {
	h := sha256.Sum256([]byte(strings.Join(historicalV2Statements(), "\n")))
	return hex.EncodeToString(h[:])
}
func migrationStatements() []string {
	out := append([]string{}, operationalDDL...)
	for _, d := range domains {
		out = append(out, d.ddl())
	}
	out = append(out, artifactDDL, artifactIndexDDL, "CREATE INDEX IF NOT EXISTS speaker_mapping_person ON speaker_mapping(workspace_id,speaker_id,recording_id)", "CREATE INDEX IF NOT EXISTS context_term_speaker ON context_term(workspace_id,speaker_id,id)", "CREATE INDEX IF NOT EXISTS speaker_alias_owner ON speaker_alias(workspace_id,speaker_id,id)")
	return append(out, originalOccurrenceIndexes...)
}
func legacyMigrationDigest() string {
	h := sha256.Sum256([]byte(strings.Join(legacyMigrationStatements(), "\n")))
	return hex.EncodeToString(h[:])
}
func historicalV3Digest() string {
	h := sha256.Sum256([]byte(strings.Join(historicalV3DDL, "\n")))
	return hex.EncodeToString(h[:])
}
func migrationDigest() string {
	h := sha256.Sum256([]byte(strings.Join(migrationStatements(), "\n")))
	return hex.EncodeToString(h[:])
}
func (s *Store) checkVersion(ctx context.Context) error {
	var v int
	var digest string
	e := s.db.QueryRowContext(ctx, "SELECT version,digest FROM catalog_schema WHERE singleton=1").Scan(&v, &digest)
	if e != nil {
		return contracts.Fail("unavailable")
	}
	if v != SchemaVersion || digest != migrationDigest() {
		return contracts.Condition("incompatible_version", "catalog_schema_incompatible")
	}
	return nil
}
func (s *Store) migrate(ctx context.Context) error {
	conn, e := s.db.Conn(ctx)
	if e != nil {
		return sanitize(e)
	}
	defer conn.Close()
	if s.backend == "sqlite" {
		if _, e = conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); e != nil {
			return sanitize(e)
		}
		defer conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA foreign_keys=ON")
	}
	tx, e := conn.BeginTx(ctx, nil)
	if e != nil {
		return sanitize(e)
	}
	defer tx.Rollback()
	if s.backend == "postgresql" {
		if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext(current_schema()))"); e != nil {
			return sanitize(e)
		}
	}
	if _, e = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS catalog_schema (singleton BIGINT PRIMARY KEY CHECK(singleton=1), version BIGINT NOT NULL, digest TEXT NOT NULL)"); e != nil {
		return sanitize(e)
	}
	var version int
	var digest string
	e = tx.QueryRowContext(ctx, "SELECT version,digest FROM catalog_schema WHERE singleton=1").Scan(&version, &digest)
	if e == nil {
		if version == 14 && digest == historicalV14Digest {
			return s.finishBiographyMigration(ctx, tx)
		}
		if version == 13 && digest == historicalV13Digest {
			return s.finishExtractionMigration(ctx, tx)
		}
		if version == 12 && digest == historicalV12Digest {
			return s.finishOriginalMigration(ctx, tx)
		}
		if version == 11 && digest == historicalV11Digest() {
			return s.finishProcessingMigration(ctx, tx)
		}
		if version == 10 && digest == historicalV10Digest() {
			return s.finishProcessingMigration(ctx, tx)
		}
		if version == 9 && digest == historicalV9Digest() {
			return s.finishMigration(ctx, tx)
		}
		if version == 8 && digest == historicalV8Digest() {
			for _, q := range migrationStatements() {
				if _, e = tx.ExecContext(ctx, q); e != nil {
					return sanitize(e)
				}
			}
			if e = s.migrateSpeakerAuthority(ctx, tx); e != nil {
				return sanitize(e)
			}
			return s.finishMigration(ctx, tx)
		}
		if version == 7 && digest == historicalV7Digest() {
			for _, q := range migrationStatements() {
				if _, e = tx.ExecContext(ctx, q); e != nil {
					return sanitize(e)
				}
			}
			if e = s.migrateSpeakerAuthority(ctx, tx); e != nil {
				return sanitize(e)
			}
			return s.finishMigration(ctx, tx)
		}
		if (version == 5 && digest == historicalV5Digest()) || (version == 6 && digest == historicalV6Digest()) {
			if e = s.migrateRecordingState(ctx, tx); e != nil {
				return sanitize(e)
			}
			for _, q := range migrationStatements() {
				if _, e = tx.ExecContext(ctx, q); e != nil {
					return sanitize(e)
				}
			}
			if e = s.migrateSpeakerAuthority(ctx, tx); e != nil {
				return sanitize(e)
			}
			return s.finishMigration(ctx, tx)
		}
		if (version == 1 && digest == legacyMigrationDigest()) || (version == 2 && digest == historicalV2Digest()) || (version == 3 && digest == historicalV3Digest()) || (version == 4 && digest == historicalV4Digest()) {
			var legacy historicalEvidence
			var e error
			if version < 4 {
				legacy, e = s.captureHistoricalEvidence(ctx, tx)
			}
			if e != nil {
				return sanitize(e)
			}
			if version == 3 {
				if _, e = tx.ExecContext(ctx, "ALTER TABLE library_cleanup ADD COLUMN legacy_location_id TEXT"); e != nil {
					return sanitize(e)
				}
			}
			if e = s.migrateIdentities(ctx, tx); e != nil {
				return sanitize(e)
			}
			for _, q := range migrationStatements() {
				if _, e = tx.ExecContext(ctx, q); e != nil {
					return sanitize(e)
				}
			}
			if version >= 3 {
				if e = s.migrateRecordingState(ctx, tx); e != nil {
					return sanitize(e)
				}
			}
			if version < 4 {
				if e = s.restoreHistoricalEvidence(ctx, tx, legacy); e != nil {
					return sanitize(e)
				}
			}
			if e = s.attestMigratedIdentities(ctx, tx); e != nil {
				return sanitize(e)
			}
			if e = s.migrateSpeakerAuthority(ctx, tx); e != nil {
				return sanitize(e)
			}
			return s.finishMigration(ctx, tx)
		}
		if version != SchemaVersion || digest != migrationDigest() {
			return contracts.Condition("incompatible_version", "catalog_schema_incompatible")
		}
		return sanitize(tx.Commit())
	}
	if e != sql.ErrNoRows {
		return sanitize(e)
	}
	for _, q := range migrationStatements() {
		if _, e = tx.ExecContext(ctx, q); e != nil {
			return sanitize(e)
		}
	}
	if _, e = s.exec(ctx, tx, "INSERT INTO catalog_schema(singleton,version,digest) VALUES(1,?,?)", SchemaVersion, migrationDigest()); e != nil {
		return sanitize(e)
	}
	return sanitize(tx.Commit())
}
func (s *Store) ensureWorkspace(ctx context.Context) error {
	_, e := s.db.ExecContext(ctx, s.query("INSERT INTO workspace(id,revision,schema_version) VALUES(?,0,?) ON CONFLICT(id) DO NOTHING"), s.workspace, SchemaVersion)
	return sanitize(e)
}
func validateRecord(value any) error {
	if biography, ok := value.(SpeakerBiography); ok {
		// The saved source identity is external and may use an opaque
		// identifier. Only the native speaker key is a catalog UUID.
		if biography.Revision < 1 {
			return contracts.Fail("invalid_request")
		}
		return validateSpeakerBiography(biography)
	}
	v := reflect.ValueOf(value)
	for _, c := range columns(v.Type()) {
		if p, ok := value.(SpeakerProfile); ok && p.State == "cleared" && c.name == "version_id" {
			continue
		}
		x := fieldValue(v, c.path)
		if x == nil {
			continue
		}
		if c.name == "local_speaker_id" {
			if id, ok := x.(string); !ok || !contracts.ValidLocalSpeakerID(id) {
				return contracts.Fail("invalid_request")
			}
		} else if c.name == "id" || (strings.HasSuffix(c.name, "_id") && c.name != "credential_id" && c.name != "cue_id") {
			if id, ok := x.(string); !ok || !contracts.ValidID(id) {
				return contracts.Fail("invalid_request")
			}
		}
	}
	switch r := value.(type) {
	case SpeakerDiscovery:
		if !validSpeakerDiscovery(r) {
			return contracts.Fail("invalid_request")
		}
	case ModelAlias:
		if !validModelAlias(r) || r.Revision < 1 {
			return contracts.Fail("invalid_request")
		}
	case ModelSource:
		if !validModelSource(r) || r.Revision < 1 {
			return contracts.Fail("invalid_request")
		}
	case RosterHeader:
		if r.Revision < 1 {
			return contracts.Fail("invalid_request")
		}
	case RosterMember:
		if r.Revision < 1 {
			return contracts.Fail("invalid_request")
		}
	case Extraction:
		if !validExtraction(r) {
			return contracts.Fail("invalid_request")
		}
	case ExtractionChunkCheckpoint:
		if !validExtractionCheckpoint(r) {
			return contracts.Fail("invalid_request")
		}
	case SavedQuery:
		if !validSaved(r) {
			return contracts.Fail("invalid_request")
		}
	case GraphLayout:
		if !validLayout(r) {
			return contracts.Fail("invalid_request")
		}
	case Speaker:
		if r.Revision < 1 || !identityText(r.Name, 512) || !identityState(r.State) {
			return contracts.Fail("invalid_request")
		}
	case SpeakerAlias:
		if !validAlias(r) {
			return contracts.Fail("invalid_request")
		}
	case Term:
		if !validTerm(r) || r.Revision < 1 {
			return contracts.Fail("invalid_request")
		}
	case Pipeline:
		if !validPipeline(r) || r.Revision < 1 {
			return contracts.Fail("invalid_request")
		}
	case Recording:
		if !validRecording(r) || r.Revision < 1 {
			return contracts.Fail("invalid_request")
		}
	case SpeakerMapping:
		if !validSpeakerMapping(r) {
			return contracts.Fail("invalid_request")
		}
	case LibraryEntry:
		if !validLibrary(r) || r.Revision < 1 {
			return contracts.Fail("invalid_request")
		}
	case OriginalOccurrence:
		if !validOriginalOccurrence(r) {
			return contracts.Fail("invalid_request")
		}
	case BaseModelInstall:
		if !validModel(r) || r.Revision < 1 {
			return contracts.Fail("invalid_request")
		}
	case Work:
		if !validWork(r) {
			return contracts.Fail("invalid_request")
		}
	case Cleanup:
		if r.Revision < 1 || !contracts.ValidID(r.EntryID) || (r.State != "pending" && r.State != "done") {
			return contracts.Fail("invalid_request")
		}
	case Profile:
		if !positive(r.Revision) || !contracts.SupportedDocumentVersion(r.Version) || !nonsecret(r.Configuration) {
			return contracts.Fail("invalid_request")
		}
	case Artifact:
		if !digestPattern.MatchString(r.Digest) || r.Size < 0 || r.Kind == "" {
			return contracts.Fail("invalid_request")
		}
	case Asset:
		if r.DurationUS < 0 || r.Role == "" {
			return contracts.Fail("invalid_request")
		}
	case MetadataSnapshot:
		if !r.Captured.valid() || r.Extractor == "" || r.Version == "" {
			return contracts.Fail("invalid_request")
		}
	case Observation:
		if r.Instance < 0 || r.Family == "" || r.Tag == "" || !validJSON(r.Raw) || !validJSON(r.Value) {
			return contracts.Fail("invalid_request")
		}
	case DateObservation:
		if r.Resolved != nil && !r.Resolved.valid() {
			return contracts.Fail("invalid_request")
		}
		if r.Basis == "" || r.Precision == "" {
			return contracts.Fail("invalid_request")
		}
	case DateSelection:
		if !positive(r.Revision) || r.Policy == "" {
			return contracts.Fail("invalid_request")
		}
	case Segment:
		if !positive(r.Revision) || !digestPattern.MatchString(r.DocumentDigest) || !contracts.ValidTextLength(r.CueID, 1, 1024) {
			return contracts.Fail("invalid_request")
		}
	case Dataset:
		if !referenceOnlyOptions(r.Options) || !validEvidenceState(r.State, r.ManifestArtifactID) {
			return contracts.Fail("invalid_request")
		}
		if (r.State == "current" && (r.InvalidatedRevision != 0 || r.InvalidatedBy != nil)) || (r.State == "invalidated" && (r.InvalidatedRevision < 1 || r.InvalidatedBy == nil || !contracts.ValidID(*r.InvalidatedBy))) {
			return contracts.Fail("invalid_request")
		}
	case DatasetMember:
		if r.Ordinal < 0 || !positive(r.SegmentRevision) {
			return contracts.Fail("invalid_request")
		}
	case TrainingRun:
		if r.Adapter == "" || !referenceOnlyOptions(r.Options) || (r.State != "current" && r.State != "invalidated") || (r.State == "invalidated" && r.PreparationArtifactID != nil) {
			return contracts.Fail("invalid_request")
		}
	case ModelVersion:
		if r.Kind == "" || !validEvidenceState(r.State, r.ManifestArtifactID) {
			return contracts.Fail("invalid_request")
		}
	case ModelAssociation:
		if !positive(r.Revision) {
			return contracts.Fail("invalid_request")
		}
	case SpeakerOutput:
		if !validSpeakerOutput(r) {
			return contracts.Fail("invalid_request")
		}
	case SpeakerProfile:
		if !validSpeakerProfile(r) {
			return contracts.Fail("invalid_request")
		}
	case ProcessingPlan:
		if !validProcessingPlan(r) {
			return contracts.Fail("invalid_request")
		}
	case ProcessingWindowCheckpoint:
		if !validProcessingCheckpoint(r) {
			return contracts.Fail("invalid_request")
		}
	case SpeakerCheckpoint:
		if !validSpeakerCheckpoint(r) {
			return contracts.Fail("invalid_request")
		}
	}
	return nil
}
func (s *Store) insertRecords(ctx context.Context, tx *sql.Tx, records Records) error {
	if e := s.guardArtifactReferences(ctx, tx, records); e != nil {
		return e
	}
	// Frozen datasets admit ordered membership only in their creation transaction.
	created := map[string]bool{}
	for _, d := range records.Datasets {
		created[d.ID] = true
	}
	for _, m := range records.Members {
		if !created[m.DatasetID] {
			return contracts.Fail("conflict")
		}
	}
	v := reflect.ValueOf(records)
	for _, d := range domains {
		items := v.FieldByName(d.field)
		cols := columns(d.typ())
		list := append([]string{"workspace_id"}, names(cols)...)
		marks := strings.TrimSuffix(strings.Repeat("?,", len(list)), ",")
		q := "INSERT INTO " + d.name + "(" + strings.Join(list, ",") + ") VALUES(" + marks + ")"
		for i := 0; i < items.Len(); i++ {
			item := items.Index(i)
			if e := validateRecord(item.Interface()); e != nil {
				return e
			}
			args := []any{s.workspace}
			for _, c := range cols {
				args = append(args, fieldValue(item, c.path))
			}
			if _, e := s.exec(ctx, tx, q, args...); e != nil {
				return e
			}
		}
	}
	var invalid int
	if e := s.validateEvidence(ctx, tx, records.Segments); e != nil {
		return e
	}
	var e error
	for _, q := range []string{
		"SELECT count(*) FROM date_selection s JOIN date_observation o ON o.workspace_id=s.workspace_id AND o.id=s.date_id WHERE s.workspace_id=? AND s.media_id<>o.media_id",
		"SELECT count(*) FROM training_run r JOIN training_dataset d ON d.workspace_id=r.workspace_id AND d.id=r.dataset_id WHERE r.workspace_id=? AND r.speaker_id<>d.speaker_id",
		"SELECT count(*) FROM model_version v JOIN training_run r ON r.workspace_id=v.workspace_id AND r.id=v.run_id JOIN speaker_model m ON m.workspace_id=v.workspace_id AND m.id=v.model_id WHERE v.workspace_id=? AND (v.dataset_id<>r.dataset_id OR m.speaker_id<>r.speaker_id)",
		"SELECT count(*) FROM training_run r WHERE r.workspace_id=? AND NOT EXISTS(SELECT 1 FROM job j WHERE j.workspace_id=r.workspace_id AND j.id=r.job_id) AND NOT EXISTS(SELECT 1 FROM work_operation w WHERE w.workspace_id=r.workspace_id AND w.id=r.job_id)",
	} {
		if e = s.row(ctx, tx, q, s.workspace).Scan(&invalid); e != nil {
			return e
		}
		if invalid > 0 {
			return contracts.Fail("invalid_request")
		}
	}
	if len(records.Segments)+len(records.Datasets)+len(records.Members)+len(records.Runs)+len(records.Versions) > 0 {
		return s.validateCorpusState(ctx, tx)
	}
	return nil
}

// Multi-table snapshots pass a transaction; single-table listings may use one
// autocommit SELECT without reserving SQLite's immediate writer transaction.
type recordReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Store) readRecords(ctx context.Context, reader recordReader, selected ...string) (Records, error) {
	return s.readRecordFields(ctx, reader, nil, selected...)
}

func (s *Store) readRecordFields(ctx context.Context, reader recordReader, fields map[string]bool, selected ...string) (Records, error) {
	var out Records
	v := reflect.ValueOf(&out).Elem()
	for _, d := range domains {
		if fields != nil && !fields[d.field] {
			continue
		}
		if len(selected) != 0 && d.field != selected[0] {
			continue
		}
		cols := columns(d.typ())
		query := "SELECT " + strings.Join(names(cols), ",") + " FROM " + d.name + " WHERE workspace_id=?"
		args := []any{s.workspace}
		if len(selected) == 3 {
			found := false
			for _, c := range cols {
				found = found || c.name == selected[1]
			}
			if !found || !contracts.ValidID(selected[2]) {
				return out, contracts.Fail("invalid_request")
			}
			query += " AND " + selected[1] + "=?"
			args = append(args, selected[2])
		}
		query += " ORDER BY " + d.primary
		rows, e := reader.QueryContext(ctx, s.query(query), args...)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			vals := make([]any, len(cols))
			ptr := make([]any, len(cols))
			for i := range vals {
				ptr[i] = &vals[i]
			}
			if e = rows.Scan(ptr...); e != nil {
				rows.Close()
				return out, e
			}
			doc := map[string]any{}
			for i, c := range cols {
				val := vals[i]
				if c.typ.Kind() == reflect.Bool {
					n, ok := val.(int64)
					if !ok || n < 0 || n > 1 {
						rows.Close()
						return out, contracts.Fail("invalid_request")
					}
					val = n == 1
				}
				if b, ok := val.([]byte); ok {
					val = string(b)
				}
				field := d.typ().Field(c.path[0])
				key := strings.Split(field.Tag.Get("json"), ",")[0]
				if len(c.path) == 2 {
					if val == nil {
						doc[key] = nil
						continue
					}
					nested, _ := doc[key].(map[string]any)
					if nested == nil {
						nested = map[string]any{}
						doc[key] = nested
					}
					sub := instantType.Field(c.path[1]).Tag.Get("json")
					nested[sub] = val
				} else {
					if c.typ == rawType {
						raw := []byte(fmt.Sprint(val))
						if e = ValidateJSON(raw); e != nil {
							rows.Close()
							return out, e
						}
						val = json.RawMessage(raw)
					}
					doc[key] = val
				}
			}
			data, e := json.Marshal(doc)
			if e != nil {
				rows.Close()
				return out, e
			}
			item := reflect.New(d.typ())
			if e = strict(data, item.Interface()); e != nil {
				rows.Close()
				return out, e
			}
			v.FieldByName(d.field).Set(reflect.Append(v.FieldByName(d.field), item.Elem()))
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	return out, nil
}
