// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"encoding/json"
	"github.com/shruggietech/insonic/internal/answers"
	sd "github.com/shruggietech/insonic/internal/speakerdiscovery"
	"github.com/shruggietech/insonic/internal/workspace"
	"time"
)

// Catalog is the shared backend-neutral authority used by runtime operations.
// Both official adapters implement it; callers never receive SQL connections.
type Catalog interface {
	YieldSpeakerWorkflow(context.Context, Work, string, json.RawMessage) (Work, error)
	SetWorkflowSpeakerProfile(context.Context, Work, string, string, int64, string) (SpeakerProfile, error)
	ApplySpeakerDiscovery(context.Context, string, string, int64, *Work) (SpeakerApplication, error)
	RetractSpeakerDiscovery(context.Context, string, string, int64, []MappingRevision) (SpeakerApplication, error)
	FreezeSpeakerDiscovery(context.Context, string, int, string) (SpeakerDiscoverySnapshot, error)
	SpeakerDiscovery(context.Context, string) (SpeakerDiscovery, error)
	AcceptSpeakerDiscovery(context.Context, Work, SpeakerDiscoverySnapshot, sd.Aggregate) (Work, error)
	ResolveSpeakerDiscovery(context.Context, string, string, int64, sd.Policy) (SpeakerDiscovery, error)
	SpeakerDiscoveryAcoustic(context.Context, string, string) (sd.AcousticEvidence, error)
	AnswerEpoch(context.Context, []string, int, int) (AnswerEpoch, error)
	AnswerCandidates(context.Context, AnswerPageRequest) (AnswerPage, error)
	ResolveAnswerEvidence(context.Context, answers.Reference, int) (answers.Item, error)
	ProcessingPlan(context.Context, string) (ProcessingPlan, error)
	ProcessingPlans(context.Context, string) ([]ProcessingPlan, error)
	CommitProcessingPlan(context.Context, Work, ProcessingPlan) (ProcessingPlan, error)
	ProcessingWindowCheckpoints(context.Context, string) ([]ProcessingWindowCheckpoint, error)
	CommitProcessingWindowCheckpoint(context.Context, Work, ProcessingWindowCheckpoint) (ProcessingWindowCheckpoint, error)
	RecoverProcessingWindowCleanup(context.Context, string) error
	EnqueueChildWork(context.Context, Work, string, string, json.RawMessage) (Work, error)
	ImportPresets(context.Context) ([]ImportPreset, error)
	MutateImportPreset(context.Context, string, string, int64, ImportPreset) (ImportPreset, error)
	Profile(context.Context, string, int64) (Profile, error)
	PortableWorkInput(context.Context, Work) (bool, string, error)
	CreateSpeakerDataset(context.Context, string, string, []CurrentReference, string, json.RawMessage, json.RawMessage, string, ...Work) (SpeakerDataset, error)
	ReplaySpeakerDataset(context.Context, string, string, json.RawMessage) (SpeakerDataset, bool, error)
	SpeakerDataset(context.Context, string) (SpeakerDataset, error)
	SpeakerDatasets(context.Context, string) ([]SpeakerDataset, error)
	CommitSpeakerOutput(context.Context, Work, SpeakerOutput) (SpeakerOutput, error)
	SpeakerOutput(context.Context, string) (SpeakerOutput, error)
	SpeakerOutputs(context.Context, string) ([]SpeakerOutput, error)
	SpeakerProfile(context.Context, string) (SpeakerProfile, error)
	SetSpeakerProfile(context.Context, string, string, int64, string) (SpeakerProfile, error)
	SpeakerCheckpoint(context.Context, string) (SpeakerCheckpoint, error)
	CommitSpeakerCheckpoint(context.Context, Work, SpeakerCheckpoint) (SpeakerCheckpoint, error)
	FreezeSpeakerMatching(context.Context, string) (SpeakerMatchingSnapshot, error)
	CommitSpeakerMatching(context.Context, Work, SpeakerMatchingSnapshot, []SpeakerMatchDecision, json.RawMessage) ([]SpeakerMapping, error)
	Artifact(context.Context, string) (Artifact, error)
	ModelAlias(context.Context, string) (ModelAlias, error)
	ModelAliases(context.Context) ([]ModelAlias, error)
	PutModelAlias(context.Context, string, int64, ModelAlias) (ModelAlias, error)
	RemoveModelAlias(context.Context, string, int64, string) (ModelAlias, error)
	ModelSource(context.Context, string) (ModelSource, error)
	ModelSources(context.Context) ([]ModelSource, error)
	PutModelSource(context.Context, string, int64, ModelSource) (ModelSource, error)
	RemoveModelSource(context.Context, string, int64, string) (ModelSource, error)
	SpeakerModelVersion(context.Context, string) (SpeakerModelLineage, error)
	Roster(context.Context, string) (Roster, error)
	ResolveSpeakers(context.Context, []string) ([]string, error)
	MutateRoster(context.Context, string, string, int64, string, []string) (Roster, error)
	CommitElectedAdmission(context.Context, Work, int, int64, LibraryEntry, *Recording, AdmissionElection, ...json.RawMessage) (LibraryEntry, *Recording, error)
	OriginalOccurrences(context.Context, string) ([]OriginalOccurrence, error)
	OriginalOccurrence(context.Context, string) (OriginalOccurrence, error)
	FindRetainedOriginal(context.Context, string, int64, string, int64) (Publication, bool, error)
	GraphTarget() string
	WithRestoredGraphProof(context.Context, *workspace.Workspace, *workspace.Workspace, func() error) error
	EnqueueGraphRebuild(context.Context, string) (Receipt, error)
	AdvanceOutboxGeneration(context.Context, string, int64, time.Duration) error
	GraphStatus(context.Context) (map[string]int64, error)
	EnqueueGraphRefresh(context.Context, string, int64, json.RawMessage) (Receipt, error)
	RenewOutbox(context.Context, OutboxClaim, time.Duration) (OutboxClaim, error)
	Extraction(context.Context, string) (Extraction, error)
	ExtractionCheckpoints(context.Context, string) ([]ExtractionChunkCheckpoint, error)
	ReserveExtractionChunk(context.Context, Work, string, string, int, int, int) (ExtractionChunkCheckpoint, error)
	CompleteExtractionChunk(context.Context, Work, ExtractionChunkCheckpoint, json.RawMessage, *int64, *int64) (ExtractionChunkCheckpoint, error)
	CommitCheckpointedExtraction(context.Context, Work, Extraction, int64, string, int) (Extraction, error)
	CommitExtraction(context.Context, Work, Extraction) (Extraction, error)
	CommitImportedExtraction(context.Context, Work, Extraction, int64) (Extraction, error)
	AcceptedExtractionWork(context.Context, string, string) (json.RawMessage, bool, error)
	SavedQueries(context.Context, string) ([]SavedQuery, error)
	PutSavedQuery(context.Context, string, int64, SavedQuery) (SavedQuery, error)
	GraphLayout(context.Context, string) (GraphLayout, error)
	PutGraphLayout(context.Context, string, int64, GraphLayout) (GraphLayout, error)
	Pipeline(context.Context, string) (Pipeline, error)
	Pipelines(context.Context, string, int) ([]Pipeline, string, error)
	PutPipeline(context.Context, string, int64, Pipeline) (Pipeline, error)
	Speaker(context.Context, string) (SpeakerIdentity, error)
	Speakers(context.Context, string, int) ([]SpeakerIdentity, string, error)
	PutSpeaker(context.Context, string, int64, SpeakerIdentity) (SpeakerIdentity, error)
	Term(context.Context, string) (Term, error)
	Terms(context.Context, string, int) ([]Term, string, error)
	PutTerm(context.Context, string, int64, Term) (Term, error)
	ContextInputs(context.Context, ContextFilter) (ContextSnapshot, error)
	CurrentSpeakerReferences(context.Context, SpeakerSelection) (SpeakerSelectionPage, error)
	ComparePriorSpeakerEvidence(context.Context, SpeakerSelection, CurrentReference, string) ([]PriorEvidenceComparison, error)
	ResolveEvidence(context.Context, CurrentReference) (ResolvedEvidence, error)
	ResolveSegment(context.Context, string, int64) (ResolvedSegment, error)
	AcceptedRecordingWork(context.Context, string, string) (json.RawMessage, bool, error)
	QueueDerivedCleanup(context.Context, string, string, string) error
	Recording(context.Context, string) (Recording, error)
	CommitRecording(context.Context, Work, int64, Recording) (Recording, error)
	CommitRecordingRepair(context.Context, Work, RecordingRepairFence, *Recording, json.RawMessage) (json.RawMessage, error)
	RecordingRepairDecision(context.Context, string, string) (json.RawMessage, bool, error)
	ConsumeRepairWindowAttempt(context.Context, Work, string, string) (int, error)
	RepairWindowAttempts(context.Context, string) (map[string]int, error)
	SpeakerMappings(context.Context, string) ([]SpeakerMapping, error)
	SetSpeakerMapping(context.Context, string, int64, SpeakerMapping) (SpeakerMapping, error)
	AcceptAnswer(context.Context, Work, AnswerCandidate, json.RawMessage) (Work, error)
	EnqueueWork(context.Context, string, string, json.RawMessage) (Work, error)
	Work(context.Context, string) (Work, error)
	Works(context.Context) ([]Work, error)
	ClaimWork(context.Context, string, string, time.Duration) (Work, error)
	RenewWork(context.Context, Work, time.Duration) (Work, error)
	CheckpointWork(context.Context, Work, string, string, json.RawMessage, time.Duration) (Work, error)
	CheckpointWorkFailure(context.Context, Work, string, json.RawMessage, time.Duration, string) (Work, error)
	CancelWork(context.Context, string, string) (Work, error)
	RetryWork(context.Context, string, string) (Work, error)
	Library(context.Context, string) (LibraryEntry, error)
	Libraries(context.Context) ([]LibraryEntry, error)
	CommitLibrary(context.Context, Work, LibraryEntry) (LibraryEntry, error)
	CommitAdmission(context.Context, Work, int, int64, LibraryEntry, *Recording, ...json.RawMessage) (LibraryEntry, *Recording, error)
	SkipAdmission(context.Context, Work, int, json.RawMessage) error
	SkipAdmissionWithOriginal(context.Context, Work, int, json.RawMessage, OriginalOccurrence) error
	AcceptedAdmissionWork(context.Context, string, int) (json.RawMessage, bool, error)
	UpdateLibrary(context.Context, string, int64, LibraryEntry) (LibraryEntry, error)
	BaseModel(context.Context, string) (BaseModelInstall, error)
	BaseModels(context.Context) ([]BaseModelInstall, error)
	CommitBaseModel(context.Context, Work, BaseModelInstall) (BaseModelInstall, error)
	Cleanups(context.Context) ([]Cleanup, error)
	LegacyCleanupPublications(context.Context, string, int64) ([]Publication, error)
	FinishCleanup(context.Context, string) error
	Backend() string
	Close() error
	RegisterWorkspace(context.Context, *workspace.Workspace) error
	Status(context.Context) (map[string]any, error)
	Revision(context.Context) (int64, error)
	Commit(context.Context, Mutation) (Receipt, error)
	NamedSetting(context.Context, string) (json.RawMessage, int64, error)
	PutNamedSetting(context.Context, string, string, int64, json.RawMessage) (Receipt, error)
	Settings(context.Context) ([]Setting, error)
	ExplorationRecords(context.Context) (int64, Records, error)
	Export(context.Context) (Snapshot, error)
	Restore(context.Context, Snapshot) error
	StartJob(context.Context, string, string, int, time.Duration) (Attempt, error)
	ReconcileJob(context.Context, string, string, string, int) (Attempt, error)
	ShowJob(context.Context, string) (Attempt, error)
	History(context.Context, string) ([]Attempt, error)
	HistoryPage(context.Context, string, int64) (HistoryPage, error)
	CancelJob(context.Context, string, string) (Attempt, error)
	RetryJob(context.Context, string, string, string, time.Duration) (Attempt, error)
	Renew(context.Context, Attempt, time.Duration) error
	RenewClaims(context.Context, string, []Attempt, time.Duration) (map[string]bool, error)
	Complete(context.Context, Attempt, string) error
	Recover(context.Context, string, time.Duration) ([]Attempt, error)
	RecoverLimit(context.Context, string, time.Duration, int) ([]Attempt, error)
	InterruptOwner(context.Context, string) error
	ClaimLease(context.Context, string, string, time.Duration) (Lease, error)
	RenewLease(context.Context, Lease, time.Duration) error
	ClaimOutbox(context.Context, string, string, time.Duration) (OutboxClaim, error)
	AcknowledgeOutbox(context.Context, OutboxClaim) error
	Publication(context.Context, string) (Publication, error)
	BeginPublication(context.Context, Publication, time.Duration) (Publication, error)
	SavePublication(context.Context, Publication, time.Duration) (Publication, error)
	AdmitPublication(context.Context, Publication) (Publication, error)
	AbortPublication(context.Context, Publication) (Publication, error)
	ArtifactReference(context.Context, string, string, bool) error
	ArtifactLease(context.Context, string, string, string, time.Duration, bool) (MaterializationLease, error)
	RenewArtifactLease(context.Context, string, string, string, time.Duration) (MaterializationLease, error)
	ExpireMaterializations(context.Context, string) ([]string, error)
	ForgetMaterialization(context.Context, string, string) error
	ClaimRetirement(context.Context, string, string, time.Duration, time.Duration) (Publication, error)
	FinishRetirement(context.Context, Publication) (Publication, error)
}

var _ Catalog = (*Store)(nil)
