// Package queue is the public facade over the store-contract module
// (ADR-0016): the Store interface, Filter, the Queue convenience facade,
// priority bands (ADR-0015), and the sentinel errors. The implementation
// stays internal; this package pins the names. Store drivers live in the
// internal/queue/sqlite and internal/queue/postgres modules and satisfy
// Store here (the public queue/sqlite + queue/postgres facades were
// retired 2026-11-23).
package queue

import (
	internalqueue "github.com/larsartmann/go-taskqueue/internal/queue"
)

// Contract types.
type (
	Store                  = internalqueue.Store
	Filter                 = internalqueue.Filter
	Queue                  = internalqueue.Queue
	Band                   = internalqueue.Band
	PriorityScore          = internalqueue.PriorityScore
	EnqueueDetail          = internalqueue.EnqueueDetail
	RequeueEvidence        = internalqueue.RequeueEvidence
	ReprioritizeEvidence   = internalqueue.ReprioritizeEvidence
	UnblockChange          = internalqueue.UnblockChange
	WatermarkEntry         = internalqueue.WatermarkEntry
	QuestionAskedDetail    = internalqueue.QuestionAskedDetail
	QuestionAnsweredDetail = internalqueue.QuestionAnsweredDetail
	ParkedDetail           = internalqueue.ParkedDetail
	AnswerRecord           = internalqueue.AnswerRecord
	Claim                  = internalqueue.Claim
	Waker                  = internalqueue.Waker
)

// Priority bands (ADR-0015).
const (
	BandBacklog = internalqueue.BandBacklog
	BandHot     = internalqueue.BandHot
	BandMachine = internalqueue.BandMachine

	BacklogMax = internalqueue.BacklogMax
	HotMin     = internalqueue.HotMin
	HotMax     = internalqueue.HotMax
	MachineMin = internalqueue.MachineMin
)

// Priority aging (ADR-0015), unblock bumps, and owner-question kinds.
const (
	PriorityAgingDaysPerPoint = internalqueue.PriorityAgingDaysPerPoint
	PriorityAgingMaxBonus     = internalqueue.PriorityAgingMaxBonus
	PrioritySourceUnblock     = internalqueue.PrioritySourceUnblock
	UnblockBumpPriority       = internalqueue.UnblockBumpPriority

	QuestionTypeInfo         = internalqueue.QuestionTypeInfo
	QuestionTypeApproval     = internalqueue.QuestionTypeApproval
	QuestionTypeConfirmation = internalqueue.QuestionTypeConfirmation
	QuestionTypeInput        = internalqueue.QuestionTypeInput
)

// Requeue classes: WHICH not-the-task's-fault refusal returned a task to
// Pending (rides task.requeued fact details; readers normalize a missing
// class on legacy facts to RequeueClassUnknown).
const (
	RequeueClassPreflight     = internalqueue.RequeueClassPreflight
	RequeueClassGate          = internalqueue.RequeueClassGate
	RequeueClassRateLimit     = internalqueue.RequeueClassRateLimit
	RequeueClassRateLimitGate = internalqueue.RequeueClassRateLimitGate
	RequeueClassQuestion      = internalqueue.RequeueClassQuestion
	RequeueClassBudget        = internalqueue.RequeueClassBudget
	RequeueClassCrushServer   = internalqueue.RequeueClassCrushServer
	RequeueClassNetwork       = internalqueue.RequeueClassNetwork
	RequeueClassUnknown       = internalqueue.RequeueClassUnknown
)

// Claim-anomaly detection (loop suspects).
const (
	ClaimAnomalyThreshold = internalqueue.ClaimAnomalyThreshold
)

var ClaimCount = internalqueue.ClaimCount

// Sentinel errors.
var (
	ErrNoTaskDue      = internalqueue.ErrNoTaskDue
	ErrEmptyType      = internalqueue.ErrEmptyType
	ErrEmptyAnswerRef = internalqueue.ErrEmptyAnswerRef
	ErrEmptyAnswer    = internalqueue.ErrEmptyAnswer
	ErrTaskDone       = internalqueue.ErrTaskDone
)

// Functions.
var (
	New                       = internalqueue.New
	BandOf                    = internalqueue.BandOf
	ClampBacklog              = internalqueue.ClampBacklog
	CountStuckRunning         = internalqueue.CountStuckRunning
	ValidQuestionType         = internalqueue.ValidQuestionType
	ParseReprioritizeEvidence = internalqueue.ParseReprioritizeEvidence
	WithRequeueSession        = internalqueue.WithRequeueSession
	RequeueSessionFrom        = internalqueue.RequeueSessionFrom
)
