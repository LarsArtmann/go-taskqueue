// Package executor is the public facade over the pluggable-execution
// module (ADR-0016): the Executor interface, Registry, and the built-in
// executors (sh, HTTP, headless agent, review, status, dlqfix,
// prioritize). The implementation stays internal; this package pins the
// names.
package executor

import (
	internalexecutor "github.com/larsartmann/go-taskqueue/internal/executor"
)

// Executor contract.
type (
	Executor = internalexecutor.Executor
	Func     = internalexecutor.Func
	Registry = internalexecutor.Registry
)

// Built-in executors.
type (
	CommandExecutor    = internalexecutor.CommandExecutor
	HTTPExecutor       = internalexecutor.HTTPExecutor
	AgentExecutor      = internalexecutor.AgentExecutor
	ReviewExecutor     = internalexecutor.ReviewExecutor
	StatusExecutor     = internalexecutor.StatusExecutor
	DLQFixExecutor     = internalexecutor.DLQFixExecutor
	PrioritizeExecutor = internalexecutor.PrioritizeExecutor
	DepBumpExecutor    = internalexecutor.DepBumpExecutor
)

// Payloads, results, and verdicts.
type (
	AgentPayload      = internalexecutor.AgentPayload
	AgentResult       = internalexecutor.AgentResult
	ToolCallFact      = internalexecutor.ToolCallFact
	ReviewPayload     = internalexecutor.ReviewPayload
	ReviewResult      = internalexecutor.ReviewResult
	ReviewVerdict     = internalexecutor.ReviewVerdict
	ReviewFinding     = internalexecutor.ReviewFinding
	StatusPayload     = internalexecutor.StatusPayload
	StatusResult      = internalexecutor.StatusResult
	StatusCompletion  = internalexecutor.StatusCompletion
	DLQFixPayload     = internalexecutor.DLQFixPayload
	DLQFixResult      = internalexecutor.DLQFixResult
	DLQFixVerdict     = internalexecutor.DLQFixVerdict
	PrioritizePayload = internalexecutor.PrioritizePayload
	PrioritizeItem    = internalexecutor.PrioritizeItem
	PrioritizeResult  = internalexecutor.PrioritizeResult
	PrioritizeVerdict = internalexecutor.PrioritizeVerdict
	DepBump           = internalexecutor.DepBump
	DepBumpRelease    = internalexecutor.DepBumpRelease
	DepBumpPayload    = internalexecutor.DepBumpPayload
	FailureEvidence   = internalexecutor.FailureEvidence
)

// Failure-evidence surfaces (evidence.go): the trail seam the evidence
// functions read, and the matchers behind `tq dlq --evidence-stage`.
type FactTrailReader = internalexecutor.FactTrailReader

// Calibration dataset (calibration.go): one row per paid run, joined by
// value to the run's verify receipt/attestation facts.
type CalibrationRow = internalexecutor.CalibrationRow

// Calibration dataset reader (calibration_read.go): the per-kind rollup
// behind `tq calibration` — rows per verdict value, approve→commits
// cross-tab, attestation refusal rates.
type (
	CalibrationKindStats = internalexecutor.CalibrationKindStats
	CalibrationSummary   = internalexecutor.CalibrationSummary
)

var (
	RecordCalibrationFailure     = internalexecutor.RecordCalibrationFailure
	SummarizeCalibration         = internalexecutor.SummarizeCalibration
	SummarizeCalibrationFiltered = internalexecutor.SummarizeCalibrationFiltered
	TrimCalibrationDataset       = internalexecutor.TrimCalibrationDataset
)

// CalibrationMaxBytes is the retention cap for calibration.jsonl (the
// pool tick trims the file to it; not a *.log, so the sidecar sweeps
// never touch it).
const CalibrationMaxBytes = internalexecutor.CalibrationMaxBytes

// CalibrationDataset is the JSONL file name of the dataset under the
// pool's log dir (one row per line; absent without a log dir).
const (
	CalibrationDataset = internalexecutor.CalibrationDataset

	// Reset-parse outcomes the calibration rows record on rate-limit
	// attempts (CalibrationRow.ResetParse): the provider reset timestamp
	// was parsed and applied, found but capped at the wait ceiling, or
	// absent/unusable — the distribution the wait-cap rules tune from.
	ResetParsed   = internalexecutor.ResetParsed
	ResetCapped   = internalexecutor.ResetCapped
	ResetUnparsed = internalexecutor.ResetUnparsed
)

var (
	LastFailureEvidence          = internalexecutor.LastFailureEvidence
	LastFailureEvidenceFromTrail = internalexecutor.LastFailureEvidenceFromTrail
	MatchesEvidenceStageSet      = internalexecutor.MatchesEvidenceStageSet
	MatchesEvidenceStage         = internalexecutor.MatchesEvidenceStage
	KnownEvidenceTerms           = internalexecutor.KnownEvidenceTerms
	UnknownEvidenceTerms         = internalexecutor.UnknownEvidenceTerms
)

// Verify receipts and the attester (receipt.go): the structured summary of one
// verify-gate run and the deterministic, model-free grading of it.
type (
	VerifyReceipt    = internalexecutor.VerifyReceipt
	VerifyOutcome    = internalexecutor.VerifyOutcome
	VerifyVerdict    = internalexecutor.VerifyVerdict
	AttestationInput = internalexecutor.AttestationInput
)

var (
	ParseVerifyCounts = internalexecutor.ParseVerifyCounts
	AttestVerify      = internalexecutor.AttestVerify
)

// Attestation refusal classes and the comparisons a verdict performed.
const (
	AttestationNoReceipt       = internalexecutor.AttestationNoReceipt
	AttestationHeadMismatch    = internalexecutor.AttestationHeadMismatch
	AttestationCommandMismatch = internalexecutor.AttestationCommandMismatch
	AttestationCountMismatch   = internalexecutor.AttestationCountMismatch

	AttestationCheckReceipt = internalexecutor.AttestationCheckReceipt
	AttestationCheckHead    = internalexecutor.AttestationCheckHead
	AttestationCheckCommand = internalexecutor.AttestationCheckCommand
	AttestationCheckCounts  = internalexecutor.AttestationCheckCounts
)

// Typed errors.
type (
	LeaseLostError           = internalexecutor.LeaseLostError
	PermanentError           = internalexecutor.PermanentError
	PreflightError           = internalexecutor.PreflightError
	QuestionPendingError     = internalexecutor.QuestionPendingError
	RateLimitError           = internalexecutor.RateLimitError
	VerifyGateError          = internalexecutor.VerifyGateError
	VerifyGateClass          = internalexecutor.VerifyGateClass
	CrushServerDeathError    = internalexecutor.CrushServerDeathError
	NetworkOutageError       = internalexecutor.NetworkOutageError
	CloseoutSessionLostError = internalexecutor.CloseoutSessionLostError
)

// Shared crush-server death detection (crushdeath.go): the error code the
// classifier keys on and the two-sided output/error matcher.
const CrushServerDeathCode = internalexecutor.CrushServerDeathCode

var DetectCrushServerDeath = internalexecutor.DetectCrushServerDeath

// Connectivity-loss detection (networkoutage.go): the code the outage
// classifier keys on and the two-sided output/error matcher whose park
// resumes the SAME crush session on retry.
const NetworkOutageCode = internalexecutor.NetworkOutageCode

var DetectNetworkOutage = internalexecutor.DetectNetworkOutage

// Repo .crushrc reader (crushrc.go): the model and reasoning effort the
// tq-managed block pins for the large slot, the only place the executor can
// learn which model a repo wants NOW.
var RepoCrushModel = internalexecutor.RepoCrushModel

// Verify-gate failure classes (see VerifyGateError).
const (
	VerifyGateDead          = internalexecutor.VerifyGateDead
	VerifyGateSlow          = internalexecutor.VerifyGateSlow
	VerifyGateEnvironmental = internalexecutor.VerifyGateEnvironmental
	VerifyGateEnvCode       = internalexecutor.VerifyGateEnvCode
)

// Receipt-verdict evidence terms (see MatchesEvidenceStage): matcher
// aliases derived from the stored write-time Attestation.
const (
	EvidenceTermVerifyOK       = internalexecutor.EvidenceTermVerifyOK
	EvidenceTermVerifyMismatch = internalexecutor.EvidenceTermVerifyMismatch
)

// IsGateArtifactDeath classifies a stored verify failure as the
// unscoped-gofmt artifact (the vendor-gofmt death class).
var IsGateArtifactDeath = internalexecutor.IsGateArtifactDeath

// LinkifyFindingCites rewrites verbatim `#finding-N` citations in a minted
// prompt into `/task/<taskID>#finding-N` anchor links, so the receiving
// fixer lands on the exact finding row of the reviewed task's detail page.
var LinkifyFindingCites = internalexecutor.LinkifyFindingCites

// Verify-gate death classes stamped into FailureEvidence.VerifyStage (see
// verifyDeathStage).
const (
	VerifyStageGofmt      = internalexecutor.VerifyStageGofmt
	VerifyStageTest       = internalexecutor.VerifyStageTest
	VerifyStageE2ETimeout = internalexecutor.VerifyStageE2ETimeout
	VerifyStageRun        = internalexecutor.VerifyStageRun
)

// Retry-failure taxonomy (see FailureEvidence.Class): why a run failed,
// stamped by the worker so autopsies and forensics never re-derive it
// from output tails.
type FailureClass = internalexecutor.FailureClass

const (
	FailureClassTransient      = internalexecutor.FailureClassTransient
	FailureClassPermanent      = internalexecutor.FailureClassPermanent
	FailureClassProviderWindow = internalexecutor.FailureClassProviderWindow
	FailureClassEnvironment    = internalexecutor.FailureClassEnvironment
)

// EnvStreakCode marks breaker-burned attempts in the journal: a
// consecutive environmental-death streak escalating into attempt burn.
const EnvStreakCode = internalexecutor.EnvStreakCode

// ErrDirtyTree rides a dirty-tree preflight refusal's cause chain so the
// worker can park the task instead of burning it via the env-streak
// breaker (foreign concurrent-agent dirt must not spend attempts).
var ErrDirtyTree = internalexecutor.ErrDirtyTree

// IsEnvironmentalDeath reports whether a terminal failure is an
// environmental death (rate limits, provider windows, breaker burns,
// red-at-base, gate-slow deadline-before-verdict) — unfixable from
// inside the repository, so autopsies can only rule wontfix.
var IsEnvironmentalDeath = internalexecutor.IsEnvironmentalDeath

// ClassifyFailure maps a failed run's error onto the retry taxonomy.
var ClassifyFailure = internalexecutor.ClassifyFailure

// Sink carries failure/result detail through the context (error and
// result sinks).
type Sink = internalexecutor.Sink

// Commit-attribution scanner (gitscan.go): which commits carry a git
// footer `key: value`.
type (
	Commit         = internalexecutor.Commit
	GitScanner     = internalexecutor.GitScanner
	GitScannerFunc = internalexecutor.GitScannerFunc
	GitLogScanner  = internalexecutor.GitLogScanner
)

// Task-type keys.
const (
	TaskTypeAgent      = internalexecutor.TaskTypeAgent
	TaskTypeReview     = internalexecutor.TaskTypeReview
	TaskTypeStatus     = internalexecutor.TaskTypeStatus
	TaskTypeDLQFix     = internalexecutor.TaskTypeDLQFix
	TaskTypePrioritize = internalexecutor.TaskTypePrioritize
	TaskTypeDepBump    = internalexecutor.TaskTypeDepBump
)

// Defaults and knobs.
const (
	DefaultAgentBinary    = internalexecutor.DefaultAgentBinary
	DefaultCloseoutPrompt = internalexecutor.DefaultCloseoutPrompt
	EvidenceTailBytes     = internalexecutor.EvidenceTailBytes
	GoEnvExperiment       = internalexecutor.GoEnvExperiment
	RedactMarker          = internalexecutor.RedactMarker
	ScopedGofmtStage      = internalexecutor.ScopedGofmtStage
	TaskTrailer           = internalexecutor.TaskTrailer
	WorktreeBranchPrefix  = internalexecutor.WorktreeBranchPrefix
)

// Worktree merge/reap seams (worktree-per-agent delivery).
var (
	MergeWorktreeBranch  = internalexecutor.MergeWorktreeBranch
	ScanWorktreeOrphans  = internalexecutor.ScanWorktreeOrphans
	ReapWorktreeOrphans  = internalexecutor.ReapWorktreeOrphans
	DeleteWorktreeBranch = internalexecutor.DeleteWorktreeBranch
	RemoveWorktree       = internalexecutor.RemoveWorktree
	ResolveRepoDir       = internalexecutor.ResolveRepoDir
)

// Verdicts.
const (
	VerdictApprove        = internalexecutor.VerdictApprove
	VerdictRequestChanges = internalexecutor.VerdictRequestChanges
	VerdictFixed          = internalexecutor.VerdictFixed
	VerdictWontFix        = internalexecutor.VerdictWontFix
)

// Sentinel errors.
var (
	ErrUnknownType                = internalexecutor.ErrUnknownType
	ErrDLQFixSummaryMissing       = internalexecutor.ErrDLQFixSummaryMissing
	ErrPrioritizeEmptyPayload     = internalexecutor.ErrPrioritizeEmptyPayload
	ErrPrioritizeSparsePayload    = internalexecutor.ErrPrioritizeSparsePayload
	ErrPrioritizeUnknownItem      = internalexecutor.ErrPrioritizeUnknownItem
	ErrPrioritizeDuplicateVerdict = internalexecutor.ErrPrioritizeDuplicateVerdict
	ErrPrioritizeMissingVerdict   = internalexecutor.ErrPrioritizeMissingVerdict
	ErrPrioritizeScoreRange       = internalexecutor.ErrPrioritizeScoreRange
	ErrDepBumpEmptyPayload        = internalexecutor.ErrDepBumpEmptyPayload
	ErrDepBumpNoWork              = internalexecutor.ErrDepBumpNoWork
	ErrDepBumpBadVersion          = internalexecutor.ErrDepBumpBadVersion
)

// Functions.
var (
	NewRegistry                = internalexecutor.NewRegistry
	NewCommandExecutor         = internalexecutor.NewCommandExecutor
	NewHTTPExecutor            = internalexecutor.NewHTTPExecutor
	NewAgentExecutor           = internalexecutor.NewAgentExecutor
	AgentVersion               = internalexecutor.AgentVersion
	CommandFromPayload         = internalexecutor.CommandFromPayload
	DetectRateLimit            = internalexecutor.DetectRateLimit
	DetectRateLimitOutcome     = internalexecutor.DetectRateLimitOutcome
	DetectVerify               = internalexecutor.DetectVerify
	Excerpt                    = internalexecutor.Excerpt
	ExtractSessionID           = internalexecutor.ExtractSessionID
	Permanent                  = internalexecutor.Permanent
	QuestionPending            = internalexecutor.QuestionPending
	RateLimited                = internalexecutor.RateLimited
	ReadTQVerify               = internalexecutor.ReadTQVerify
	RenderAgentPayload         = internalexecutor.RenderAgentPayload
	ReadVerdict                = internalexecutor.ReadVerdict
	RequireVerdict             = internalexecutor.RequireVerdict
	RedactSecrets              = internalexecutor.RedactSecrets
	SecretHits                 = internalexecutor.SecretHits
	SetFailureEvidence         = internalexecutor.SetFailureEvidence
	SetVerifyFailureEvidence   = internalexecutor.SetVerifyFailureEvidence
	EnrichFailureEvidenceFiles = internalexecutor.EnrichFailureEvidenceFiles
	SetResultDetail            = internalexecutor.SetResultDetail
	SetSession                 = internalexecutor.SetSession
	SetSessionResume           = internalexecutor.SetSessionResume
	SetResetParse              = internalexecutor.SetResetParse
	WithFactTrail              = internalexecutor.WithFactTrail
	FactTrailFrom              = internalexecutor.FactTrailFrom
	LastSessionFromTrail       = internalexecutor.LastSessionFromTrail
	StaleVerifyReasons         = internalexecutor.StaleVerifyReasons
	SweepSidecars              = internalexecutor.SweepSidecars
	SweepSidecarsByBytes       = internalexecutor.SweepSidecarsByBytes
	ParseResult                = internalexecutor.ParseResult
	ParseDLQFixResult          = internalexecutor.ParseDLQFixResult
	ParsePrioritizeResult      = internalexecutor.ParsePrioritizeResult
	NewSink                    = internalexecutor.NewSink
	NewDepBumpExecutor         = internalexecutor.NewDepBumpExecutor
	IsStableSemver             = internalexecutor.IsStableSemver
)

// Review-finding vocabulary (internal finding.go): review/dlqfix results
// carry findings, so the facade mirrors the scale and the merge seam.
const (
	RiskLow    = internalexecutor.RiskLow
	RiskMedium = internalexecutor.RiskMedium
	RiskHigh   = internalexecutor.RiskHigh
)

var MergeFindings = internalexecutor.MergeFindings

type Finding = internalexecutor.Finding

// Worktree delivery remnant scanning (worktreereap.go): the orphan reaper
// surfaces tq/* checkouts and branches whose task is no longer in-flight.
type WorktreeOrphan = internalexecutor.WorktreeOrphan
