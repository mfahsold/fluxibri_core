import Lean

/- The receipt job has two branches and an immutable input version. A
   running entry owns one logical reservation identified by its generation.
   The proof treats an already validated receipt as an opaque value. -/

namespace ReceiptWork

structure Receipt where
  attempt : Nat
  version : String
  value : Nat
  deriving DecidableEq

inductive Phase where
  | pending
  | running
  | accepted (receipt : Receipt)
  deriving DecidableEq

structure Entry where
  attempt : Nat := 0
  phase : Phase := .pending

def Entry.receipt? (entry : Entry) : Option Receipt :=
  match entry.phase with
  | .accepted receipt => some receipt
  | _ => none

inductive AttemptAction where
  | start
  | settle (attempt : Nat) (version : String) (value : Option Nat)

def Entry.apply (entry : Entry) (expected : String) : AttemptAction → Entry
  | .start =>
    match entry.phase with
    | .accepted _ => entry
    | _ => ⟨entry.attempt + 1, .running⟩
  | .settle attempt version value =>
    if entry.phase = .running ∧ attempt = entry.attempt ∧ version = expected then
      { entry with phase := match value with
        | some payload => .accepted ⟨attempt, version, payload⟩
        | none => .pending }
    else entry

theorem stale_settlement_keeps_entry (entry : Entry) (expected version : String) (attempt : Nat)
    (value : Option Nat) (stale : attempt ≠ entry.attempt ∨ version ≠ expected) :
    entry.apply expected (.settle attempt version value) = entry := by
  rcases stale with oldAttempt | wrongVersion
  · simp [Entry.apply, oldAttempt]
  · simp [Entry.apply, wrongVersion]

theorem accepted_entry_is_final (entry : Entry) (expected : String) (action : AttemptAction)
    (receipt : Receipt) (accepted : entry.receipt? = some receipt) :
    entry.apply expected action = entry := by
  cases phase : entry.phase with
  | pending | running => simp [Entry.receipt?, phase] at accepted
  | accepted => cases action <;> simp [Entry.apply, phase]

theorem start_advances_unfinished_generation (entry : Entry) (expected : String)
    (unfinished : entry.receipt? = none) :
    (entry.apply expected .start).attempt = entry.attempt + 1 := by
  cases phase : entry.phase with
  | pending | running => simp [Entry.apply, phase]
  | accepted => simp [Entry.receipt?, phase] at unfinished

theorem entry_generation_never_decreases (entry : Entry) (expected : String) (action : AttemptAction) :
    entry.attempt ≤ (entry.apply expected action).attempt := by
  cases action with
  | start => cases phase : entry.phase <;> simp [Entry.apply, phase]
  | settle attempt version value =>
    by_cases current : entry.phase = .running ∧ attempt = entry.attempt ∧ version = expected <;>
      simp [Entry.apply, current]

def Entry.validFor (entry : Entry) (expected : String) : Prop :=
  ∀ receipt, entry.receipt? = some receipt →
    receipt.version = expected ∧ receipt.attempt = entry.attempt

theorem apply_keeps_receipt_scoped (entry : Entry) (expected : String) (action : AttemptAction)
    (valid : entry.validFor expected) : (entry.apply expected action).validFor expected := by
  cases action with
  | start =>
    cases phase : entry.phase with
    | pending | running => simp [Entry.apply, Entry.validFor, Entry.receipt?, phase]
    | accepted => simpa [Entry.apply, phase] using valid
  | settle attempt version value =>
    by_cases current : entry.phase = .running ∧ attempt = entry.attempt ∧ version = expected
    · cases value <;> simp [Entry.apply, current, Entry.validFor, Entry.receipt?]
    · simpa [Entry.apply, current] using valid

inductive Branch where
  | left
  | right

structure Publication where
  left : Receipt
  right : Receipt

structure State where
  version : String
  left : Entry := {}
  right : Entry := {}
  publication : Option Publication := none

def State.entry (state : State) : Branch → Entry
  | .left => state.left
  | .right => state.right

def State.candidate (state : State) : Option Publication := do
  let left ← state.left.receipt?
  let right ← state.right.receipt?
  if left.version = state.version ∧ right.version = state.version then
    some ⟨left, right⟩
  else none

inductive Action where
  | branch (branch : Branch) (attemptAction : AttemptAction)
  | publish

def State.apply (state : State) : Action → State
  | .branch .left action => { state with left := state.left.apply state.version action }
  | .branch .right action => { state with right := state.right.apply state.version action }
  | .publish => { state with publication := state.publication.orElse (fun () => state.candidate) }

theorem action_keeps_version (state : State) (action : Action) :
    (state.apply action).version = state.version := by
  cases action with
  | branch branch _ => cases branch <;> rfl
  | publish => rfl

theorem action_generation_never_decreases (state : State) (action : Action) (branch : Branch) :
    (state.entry branch).attempt ≤ ((state.apply action).entry branch).attempt := by
  cases action with
  | branch target change =>
    cases target <;> cases branch <;>
      simp only [State.apply, State.entry, Nat.le_refl]
    · exact entry_generation_never_decreases _ _ _
    · exact entry_generation_never_decreases _ _ _
  | publish => cases branch <;> exact Nat.le_refl _

theorem stale_settlement_is_noop (state : State) (branch : Branch) (attempt : Nat) (version : String)
    (value : Option Nat) (stale : attempt ≠ (state.entry branch).attempt ∨ version ≠ state.version) :
    state.apply (.branch branch (.settle attempt version value)) = state := by
  cases branch <;> simp only [State.entry] at stale
  · simp [State.apply, stale_settlement_keeps_entry _ _ _ _ _ stale]
  · simp [State.apply, stale_settlement_keeps_entry _ _ _ _ _ stale]

theorem action_keeps_receipt (state : State) (action : Action) (branch : Branch) (receipt : Receipt)
    (accepted : (state.entry branch).receipt? = some receipt) :
    ((state.apply action).entry branch).receipt? = some receipt := by
  cases action with
  | branch target change =>
    cases target <;> cases branch <;>
      simp only [State.apply, State.entry] at accepted ⊢
    · rw [accepted_entry_is_final _ _ _ _ accepted]
      exact accepted
    · exact accepted
    · exact accepted
    · rw [accepted_entry_is_final _ _ _ _ accepted]
      exact accepted
  | publish => cases branch <;> exact accepted

theorem action_keeps_branch_scope (state : State) (action : Action) (branch : Branch)
    (valid : (state.entry branch).validFor state.version) :
    ((state.apply action).entry branch).validFor (state.apply action).version := by
  cases action with
  | branch target change =>
    cases target <;> cases branch <;> simp only [State.apply, State.entry] at valid ⊢
    · exact apply_keeps_receipt_scoped _ _ _ valid
    · exact valid
    · exact valid
    · exact apply_keeps_receipt_scoped _ _ _ valid
  | publish => cases branch <;> exact valid

def Publication.validFor (publication : Publication) (state : State) : Prop :=
  state.left.receipt? = some publication.left ∧ state.right.receipt? = some publication.right ∧
  publication.left.version = state.version ∧ publication.right.version = state.version

theorem candidate_has_complete_same_version_receipts (state : State) (publication : Publication)
    (built : state.candidate = some publication) : publication.validFor state := by
  cases left : state.left.receipt? with
  | none => simp [State.candidate, left] at built
  | some l =>
    cases right : state.right.receipt? with
    | none => simp [State.candidate, left, right] at built
    | some r =>
      by_cases version : l.version = state.version ∧ r.version = state.version
      · simp [State.candidate, left, right, version] at built
        subst publication
        exact ⟨left, right, version.1, version.2⟩
      · simp [State.candidate, left, right, version] at built

theorem action_keeps_publication (state : State) (action : Action) (publication : Publication)
    (published : state.publication = some publication) :
    (state.apply action).publication = some publication := by
  cases action with
  | branch branch _ => cases branch <;> exact published
  | publish => simp [State.apply, published, Option.orElse]

theorem action_keeps_publication_sound (state : State) (action : Action) (publication : Publication)
    (before : ∀ old, state.publication = some old → old.validFor state)
    (published : (state.apply action).publication = some publication) :
    publication.validFor (state.apply action) := by
  cases existing : state.publication with
  | some old =>
    have same := (action_keeps_publication state action old existing).symm.trans published
    have samePublication : old = publication := Option.some.inj same
    subst publication
    obtain ⟨left, right, sameLeft, sameRight⟩ := before old existing
    exact ⟨action_keeps_receipt state action .left old.left left,
      action_keeps_receipt state action .right old.right right,
      sameLeft.trans (action_keeps_version state action).symm,
      sameRight.trans (action_keeps_version state action).symm⟩
  | none =>
    cases action with
    | branch branch _ => cases branch <;> simp [State.apply, existing] at published
    | publish =>
      have built : state.candidate = some publication := by
        simpa [State.apply, existing, Option.orElse] using published
      exact candidate_has_complete_same_version_receipts state publication built

theorem trace_keeps_receipt (actions : List Action) (state : State) (branch : Branch) (receipt : Receipt)
    (accepted : (state.entry branch).receipt? = some receipt) :
    (((actions.foldl State.apply state).entry branch).receipt?) = some receipt := by
  induction actions generalizing state with
  | nil => exact accepted
  | cons action rest inductionHypothesis =>
    exact inductionHypothesis _ (action_keeps_receipt state action branch receipt accepted)

theorem trace_generation_never_decreases (actions : List Action) (state : State) (branch : Branch) :
    (state.entry branch).attempt ≤ ((actions.foldl State.apply state).entry branch).attempt := by
  induction actions generalizing state with
  | nil => exact Nat.le_refl _
  | cons action rest inductionHypothesis =>
    exact Nat.le_trans (action_generation_never_decreases state action branch) (inductionHypothesis _)

theorem trace_keeps_publication (actions : List Action) (state : State) (publication : Publication)
    (published : state.publication = some publication) :
    (actions.foldl State.apply state).publication = some publication := by
  induction actions generalizing state with
  | nil => exact published
  | cons action rest inductionHypothesis =>
    exact inductionHypothesis _ (action_keeps_publication state action publication published)

theorem trace_keeps_branch_scope (actions : List Action) (state : State) (branch : Branch)
    (before : (state.entry branch).validFor state.version) :
    ((actions.foldl State.apply state).entry branch).validFor (actions.foldl State.apply state).version := by
  induction actions generalizing state with
  | nil => exact before
  | cons action rest inductionHypothesis =>
    exact inductionHypothesis _ (action_keeps_branch_scope state action branch before)

theorem trace_keeps_publication_sound (actions : List Action) (state : State)
    (before : ∀ old, state.publication = some old → old.validFor state)
    (publication : Publication) (published : (actions.foldl State.apply state).publication = some publication) :
    publication.validFor (actions.foldl State.apply state) := by
  induction actions generalizing state with
  | nil => exact before publication published
  | cons action rest inductionHypothesis =>
    exact inductionHypothesis _ (fun old => action_keeps_publication_sound state action old before) published

theorem published_join_has_complete_same_version_receipts (actions : List Action) (version : String)
    (publication : Publication)
    (published : (actions.foldl State.apply { version := version }).publication = some publication) :
    publication.validFor (actions.foldl State.apply { version := version }) := by
  exact trace_keeps_publication_sound actions _ (by simp) publication published

structure ProbeAction where
  kind : String
  stage : Nat
  attempt : Nat
  version : String
  value : Nat
  deriving Lean.FromJson

structure Probe where
  version : String
  actions : List ProbeAction
  deriving Lean.FromJson

def ProbeAction.decode (action : ProbeAction) : Except String Action := do
  let branch ← match action.stage with
    | 0 => pure Branch.left
    | 1 => pure Branch.right
    | _ => throw "A receipt branch must be 0 or 1"
  match action.kind with
  | "start" => pure (.branch branch .start)
  | "accept" => pure (.branch branch (.settle action.attempt action.version (some action.value)))
  | "release" => pure (.branch branch (.settle action.attempt action.version none))
  | _ => throw "Unknown receipt transition"

def Entry.observe (entry : Entry) : Lean.Json :=
  let (phase, data) : String × List (String × Lean.Json) := match entry.phase with
    | .pending => ("pending", [])
    | .running => ("active", [])
    | .accepted receipt => ("accepted", [("receipt", Lean.Json.mkObj [("value", Lean.toJson receipt.value)])])
  Lean.Json.mkObj ([("attempt", Lean.toJson entry.attempt), ("state", Lean.toJson phase)] ++ data)

def State.observe (state : State) : Lean.Json :=
  Lean.Json.mkObj [
    ("version", Lean.toJson state.version),
    ("stages", Lean.toJson [state.left.observe, state.right.observe]),
    ("join_ready", Lean.toJson state.candidate.isSome)
  ]

def observeTrace (state : State) : List Action → List Lean.Json
  | [] => [state.observe]
  | action :: remaining => state.observe :: observeTrace (state.apply action) remaining

def probe (input : Probe) : Except String (List Lean.Json) := do
  let actions ← input.actions.mapM ProbeAction.decode
  return observeTrace { version := input.version } actions

end ReceiptWork

def main : IO Unit := do
  let input ← IO.getStdin
  let output ← IO.getStdout
  repeat
    let line ← input.getLine
    if line.isEmpty then break
    match (Lean.Json.parse line >>= Lean.fromJson? >>= ReceiptWork.probe) with
    | .error message => throw (IO.userError message)
    | .ok states => output.putStrLn (Lean.toJson states).compress
