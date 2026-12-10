//go:build integration

package catalog

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"github.com/shruggietech/insonic/internal/contracts"
	"os"
	"strings"
	"testing"
)

func postgresStore(t *testing.T, id string) *Store {
	t.Helper()
	dsn := os.Getenv("INSONIC_FIXTURE_POSTGRES")
	if dsn == "" {
		t.Fatal("INSONIC_FIXTURE_POSTGRES is required for integration acceptance")
	}
	cfg, e := pgx.ParseConfig(dsn)
	if e != nil {
		t.Fatal("invalid disposable fixture configuration")
	}
	schema := "test_" + strings.ReplaceAll(contracts.ID(), "-", "")
	auth, _ := json.Marshal(Credentials{cfg.User, cfg.Password})
	secrets := SessionSecrets{"fixture": auth}
	store, e := OpenPostgreSQL(context.Background(), PostgreSQLConfig{Host: cfg.Host, Port: cfg.Port, Database: cfg.Database, Schema: schema, TLSMode: "local", CredentialID: "fixture"}, id, secrets, true)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		store.db.ExecContext(context.Background(), "DROP SCHEMA \""+schema+"\" CASCADE")
		store.Close()
	})
	return store
}
func TestPostgreSQLCatalogContract(t *testing.T) {
	contractSuite(t, func(id string) *Store { return postgresStore(t, id) })
}
func TestPostgreSQLLibraryBrowseSnapshot(t *testing.T) {
	libraryBrowseSnapshotSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLExtractionCheckpoints(t *testing.T) {
	extractionCheckpointSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLSpeakerBiographies(t *testing.T) {
	store := postgresStore(t, contracts.ID())
	speaker := biographySpeakerFixture(t, store, "A retained identity")
	setV14BiographyFixture(t, store)
	ctx := context.Background()
	if err := store.migrate(ctx); err != nil {
		t.Fatal("v14 PostgreSQL migration", err)
	}
	if got, err := store.Speaker(ctx, speaker.Speaker.ID); err != nil || got.Speaker != speaker.Speaker {
		t.Fatal("v14 speaker changed during migration", err)
	}
	speakerBiographySuite(t, store)
}
func TestPostgreSQLSpeakerBiographyResearch(t *testing.T) {
	speakerBiographyResearchSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLIdentityDomains(t *testing.T) { identitySuite(t, postgresStore(t, contracts.ID())) }
func TestPostgreSQLCurrentSpeakerSelection(t *testing.T) {
	selectionSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLAnswerEvidence(t *testing.T) {
	answerEvidenceSuite(t, postgresStore(t, contracts.ID()))
	answerNeighborBoundarySuite(t, postgresStore(t, contracts.ID()))
	answerOriginSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLSpeakerSelectionEpoch(t *testing.T) {
	selectionEpochSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLPriorSpeakerEvidence(t *testing.T) {
	priorEvidenceSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLDurableJobs(t *testing.T)   { jobSuite(t, postgresStore(t, contracts.ID())) }
func TestPostgreSQLOrderedOutbox(t *testing.T) { outboxSuite(t, postgresStore(t, contracts.ID())) }
func TestPostgreSQLSecurityAndConcurrency(t *testing.T) {
	securitySuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLCorpusAssociations(t *testing.T) { corpusSuite(t, postgresStore(t, contracts.ID())) }
func TestPostgreSQLSpeakerModelsAndMatching(t *testing.T) {
	speakerModelSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLArtifactAuthority(t *testing.T) {
	artifactAuthoritySuite(t, postgresStore(t, contracts.ID()), func(id string) *Store { return postgresStore(t, id) })
}
func TestPostgreSQLArtifactRetirementRaces(t *testing.T) {
	artifactRaceSuite(t, postgresStore(t, contracts.ID()))
}
func TestCrossBackendRoundTrip(t *testing.T) {
	ctx := context.Background()
	id := contracts.ID()
	local := localStore(t, id)
	job, e := local.StartJob(ctx, contracts.ID(), contracts.ID(), 1000, leaseTTLForTest)
	if e != nil {
		t.Fatal(e)
	}
	snap, e := local.Export(ctx)
	if e != nil {
		t.Fatal(e)
	}
	server := postgresStore(t, id)
	if e = server.Restore(ctx, snap); e != nil {
		t.Fatal(e)
	}
	if e = server.Complete(ctx, job, "succeeded"); e == nil {
		t.Fatal("restored authority accepted")
	}
	next, e := server.Recover(ctx, contracts.ID(), leaseTTLForTest)
	if e != nil || len(next) != 1 || next[0].Generation != 2 {
		t.Fatalf("recovery %+v %v", next, e)
	}
	if e = server.Complete(ctx, next[0], "succeeded"); e != nil {
		t.Fatal(e)
	}
	back, e := server.Export(ctx)
	if e != nil {
		t.Fatal(e)
	}
	restored := localStore(t, id)
	if e = restored.Restore(ctx, back); e != nil {
		t.Fatal(e)
	}
	history, e := restored.History(ctx, job.JobID)
	if e != nil || len(history) != 2 || history[1].State != "succeeded" {
		t.Fatalf("round trip %+v %v", history, e)
	}
}

const leaseTTLForTest = 5000000000

func TestPostgreSQLConvergence(t *testing.T) {
	convergenceSuite(t, postgresStore(t, contracts.ID()), func(id string) *Store { return postgresStore(t, id) })
}

func TestPostgreSQLCredentialOptionAliases(t *testing.T) {
	credentialOptionsSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLAckReconciliation(t *testing.T) {
	ackReconciliationSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLSnapshotCellTypes(t *testing.T) {
	snapshotCellSuite(t, postgresStore(t, contracts.ID()), func(id string) *Store { return postgresStore(t, id) })
}

func TestPostgreSQLCheckpointReceipts(t *testing.T) {
	checkpointReceiptSuite(t, postgresStore(t, contracts.ID()), func(id string) *Store { return postgresStore(t, id) })
}
func TestPostgreSQLSelectedRoutingAndTLS(t *testing.T) {
	cfg, e := pgx.ParseConfig(os.Getenv("INSONIC_FIXTURE_POSTGRES"))
	if e != nil {
		t.Fatal("fixture configuration")
	}
	t.Setenv("PGHOST", "invalid.invalid")
	t.Setenv("PGPORT", "1")
	t.Setenv("PGUSER", "ambient-user")
	t.Setenv("PGPASSWORD", "ambient-password")
	s := postgresStore(t, contracts.ID())
	if s.Backend() != "postgresql" {
		t.Fatal("ambient route or fallback")
	}
	auth, _ := json.Marshal(Credentials{cfg.User, cfg.Password})
	secret := SessionSecrets{"fixture": auth}
	c := PostgreSQLConfig{Host: cfg.Host, Port: cfg.Port, Database: cfg.Database, Schema: "unused", TLSMode: "verify-full", CredentialID: "fixture"}
	if got, e := OpenPostgreSQL(context.Background(), c, contracts.ID(), secret, true); e == nil {
		got.Close()
		t.Fatal("plaintext fallback from TLS")
	}
	c.TLSMode = "local"
	bad, _ := json.Marshal(Credentials{cfg.User, "wrong-fixture-password"})
	if got, e := OpenPostgreSQL(context.Background(), c, contracts.ID(), SessionSecrets{"fixture": bad}, true); e == nil {
		got.Close()
		t.Fatal("invalid authentication accepted")
	}
	if got, e := OpenPostgreSQL(context.Background(), c, contracts.ID(), SessionSecrets{"fixture": json.RawMessage(`{"username":"fixture","password":"x","unknown":true}`)}, true); e == nil {
		got.Close()
		t.Fatal("ambiguous credentials accepted")
	}
}

func TestPostgreSQLWorkAuthority(t *testing.T) { workSuite(t, postgresStore(t, contracts.ID())) }
func TestPostgreSQLTypedFailurePersistence(t *testing.T) {
	typedFailureSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLCurrentLibrary(t *testing.T) { librarySuite(t, postgresStore(t, contracts.ID())) }

func TestPostgreSQLRetainedOriginalOccurrences(t *testing.T) {
	originalOccurrencesSuite(t, postgresStore(t, contracts.ID()), func(id string) *Store { return postgresStore(t, id) })
}

func TestPostgreSQLBaseModelInstall(t *testing.T) { modelSuite(t, postgresStore(t, contracts.ID())) }
func TestPostgreSQLModelReferences(t *testing.T) {
	modelReferenceSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLLatestCurrentProof(t *testing.T) {
	latestCurrentProofSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLCleanupSnapshotProof(t *testing.T) {
	cleanupSnapshotProofSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLCurrentRecordingProofs(t *testing.T) {
	recordingSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLReferenceEvidenceReplacement(t *testing.T) {
	evidenceReplacementSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLPopulatedSchema3EvidenceMigration(t *testing.T) {
	historicalEvidenceMigrationSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLSavedDefinitionsAndLayouts(t *testing.T) { savedQuerySuite(t, postgresStore) }

func TestPostgreSQLAssistanceSettings(t *testing.T) { namedSettingSuite(t, postgresStore) }

func TestPostgreSQLCompositeAdmission(t *testing.T) {
	admissionSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLDeclaredRosters(t *testing.T) { rosterSuite(t, postgresStore(t, contracts.ID())) }

func TestPostgreSQLImportPresets(t *testing.T) { importPresetSuite(t, postgresStore) }

func TestPostgreSQLProcessingWindows(t *testing.T) {
	processingWindowsSuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLProcessingInvalidation(t *testing.T) {
	processingInvalidationSuite(t, func(t *testing.T) *Store { return postgresStore(t, contracts.ID()) })
}
func TestPostgreSQLPublishedV10ProcessingMigration(t *testing.T) {
	processingMigrationSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLWindowedSpeakerEvidenceTracks(t *testing.T) {
	windowedEvidenceSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLProcessingOrphanCleanup(t *testing.T) {
	processingOrphanCleanupSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLRecordingRepairFencesAndReplay(t *testing.T) {
	recordingRepairSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLAnswerWorkFence(t *testing.T) {
	answerWorkSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLSpeakerDiscovery(t *testing.T) {
	speakerDiscoverySuite(t, postgresStore(t, contracts.ID()))
}
func TestPostgreSQLDiscoveryPortable(t *testing.T) {
	discoveryPortableSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLDiscoveryAcoustic(t *testing.T) {
	discoveryAcousticSuite(t, func(t *testing.T) *Store { return postgresStore(t, contracts.ID()) })
}
func TestPostgreSQLDiscoveryFencesAndInvalidation(t *testing.T) {
	for _, mode := range []string{"foreign", "generation", "cancel", "selection", "max-cues", "revision", "source", "alias", "roster", "owner"} {
		t.Run(mode, func(t *testing.T) { discoveryMutationCase(t, postgresStore(t, contracts.ID()), mode) })
	}
}

func TestPostgreSQLDiscoveryMatchingCompletion(t *testing.T) {
	discoveryMatchingCompletionSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLContextualApplication(t *testing.T) {
	contextualApplicationSuite(t, postgresStore(t, contracts.ID()))
	contextualInvalidationSuite(t, func() *Store { return postgresStore(t, contracts.ID()) })
	speakerWorkflowSuite(t, postgresStore(t, contracts.ID()))
}

func TestPostgreSQLNewerCatalogRefusal(t *testing.T) { newerMigrationSuite(t, postgresStore) }
