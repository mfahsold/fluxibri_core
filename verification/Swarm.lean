import Lean

/- One bounded simulated run. Stages below `shards` are independent shards;
   stage `shards` is the join. Costs are caller-supplied estimates. -/

namespace Swarm

structure Limits where
  shards : Nat
  slots : Nat
  budget : Nat
  deriving Lean.FromJson

structure Reservation where
  stage : Nat
  cost : Nat
  deriving Lean.ToJson, DecidableEq

structure State where
  spent : Nat := 0
  active : List Reservation := []
  succeeded : List Nat := []
  failed : List Nat := []
  deriving Lean.ToJson

def State.reserved (state : State) : Nat := (state.active.map Reservation.cost).sum

def joinReady (shards : Nat) (state : State) : Bool :=
  (List.range shards).all (fun stage => state.succeeded.contains stage && !state.failed.contains stage)

def mayStart (limits : Limits) (state : State) (stage cost : Nat) (fresh : Bool) : Prop :=
  fresh = true ∧ 0 < limits.shards ∧ stage ≤ limits.shards ∧ 0 < cost ∧
  state.active.length < limits.slots ∧ state.spent + state.reserved + cost ≤ limits.budget ∧
  stage ∉ state.succeeded ∧ stage ∉ state.failed ∧ stage ∉ state.active.map Reservation.stage ∧
  (stage < limits.shards ∨ joinReady limits.shards state = true)

instance (limits : Limits) (state : State) (stage cost : Nat) (fresh : Bool) :
    Decidable (mayStart limits state stage cost fresh) := by
  unfold mayStart
  infer_instance

def tryStart (limits : Limits) (state : State) (stage cost : Nat) (fresh : Bool) : Option State :=
  if mayStart limits state stage cost fresh then
    some { state with active := ⟨stage, cost⟩ :: state.active }
  else none

theorem tryStart_admitted (limits : Limits) (state next : State) (stage cost : Nat) (fresh : Bool)
    (admitted : tryStart limits state stage cost fresh = some next) :
    next = { state with active := ⟨stage, cost⟩ :: state.active } ∧
    mayStart limits state stage cost fresh := by
  by_cases allowed : mayStart limits state stage cost fresh
  · simp [tryStart, allowed] at admitted
    exact ⟨admitted.symm, allowed⟩
  · simp [tryStart, allowed] at admitted

theorem tryStart_respects_limits (limits : Limits) (state next : State) (stage cost : Nat)
    (fresh : Bool) (admitted : tryStart limits state stage cost fresh = some next) :
    next.active.length ≤ limits.slots ∧ next.spent + next.reserved ≤ limits.budget := by
  obtain ⟨rfl, _, _, _, _, slot, budget, _⟩ :=
    tryStart_admitted limits state next stage cost fresh admitted
  have fits : state.active.length + 1 ≤ limits.slots := by omega
  constructor
  · simpa using fits
  · simpa [State.reserved, Nat.add_left_comm, Nat.add_comm, Nat.add_assoc] using budget

theorem no_start_with_stale_signal (limits : Limits) (state : State) (stage cost : Nat) :
    tryStart limits state stage cost false = none := by
  simp [tryStart, mayStart]

theorem join_needs_every_shard (limits : Limits) (state next : State) (cost stage : Nat)
    (fresh : Bool) (required : stage < limits.shards)
    (admitted : tryStart limits state limits.shards cost fresh = some next) :
    stage ∈ state.succeeded ∧ stage ∉ state.failed := by
  obtain ⟨_, _, _, _, _, _, _, _, _, _, ready⟩ :=
    tryStart_admitted limits state next limits.shards cost fresh admitted
  have complete : joinReady limits.shards state = true := ready.resolve_left (Nat.lt_irrefl _)
  simp [joinReady, List.all_eq_true] at complete
  exact complete stage required

theorem terminal_stage_cannot_restart (limits : Limits) (state : State) (stage cost : Nat)
    (fresh : Bool) (finished : stage ∈ state.succeeded ∨ stage ∈ state.failed) :
    tryStart limits state stage cost fresh = none := by
  rcases finished with succeeded | failed
  · simp [tryStart, mayStart, succeeded]
  · simp [tryStart, mayStart, failed]

def removeReservation (stage : Nat) : List Reservation → Option (Reservation × List Reservation)
  | [] => none
  | item :: rest =>
    if item.stage = stage then some (item, rest)
    else (removeReservation stage rest).map (fun (taken, remaining) => (taken, item :: remaining))

theorem removeReservation_accounted (stage : Nat) (active remaining : List Reservation)
    (taken : Reservation) (removed : removeReservation stage active = some (taken, remaining)) :
    taken.cost + (remaining.map Reservation.cost).sum = (active.map Reservation.cost).sum ∧
    remaining.length + 1 = active.length := by
  induction active generalizing remaining with
  | nil => simp [removeReservation] at removed
  | cons item rest inductionHypothesis =>
    by_cases sameStage : item.stage = stage
    · simp [removeReservation, sameStage] at removed
      obtain ⟨rfl, rfl⟩ := removed
      simp
    · cases found : removeReservation stage rest with
      | none => simp [removeReservation, sameStage, found] at removed
      | some pair =>
        obtain ⟨actual, tail⟩ := pair
        simp [removeReservation, sameStage, found] at removed
        obtain ⟨rfl, rfl⟩ := removed
        obtain ⟨cost, length⟩ := inductionHypothesis tail found
        constructor <;> simp only [List.map_cons, List.sum_cons, List.length_cons] <;> omega

def finish (state : State) (stage : Nat) (success : Bool) : Option State :=
  (removeReservation stage state.active).map fun (reservation, remaining) =>
    { spent := state.spent + reservation.cost
      active := remaining
      succeeded := if success then stage :: state.succeeded else state.succeeded
      failed := if success then state.failed else stage :: state.failed }

theorem finish_keeps_accounted_cost (state next : State) (stage : Nat) (success : Bool)
    (settled : finish state stage success = some next) :
    next.spent + next.reserved = state.spent + state.reserved ∧
    next.active.length + 1 = state.active.length := by
  cases removed : removeReservation stage state.active with
  | none => simp [finish, removed] at settled
  | some pair =>
    obtain ⟨reservation, remaining⟩ := pair
    have accounted := removeReservation_accounted stage state.active remaining reservation removed
    simp [finish, removed] at settled
    subst next
    simpa [State.reserved, Nat.add_assoc] using And.intro
      (congrArg (state.spent + ·) accounted.1) accounted.2

theorem failed_finish_records_no_success (state next : State) (stage : Nat)
    (settled : finish state stage false = some next) :
    next.succeeded = state.succeeded ∧ stage ∈ next.failed := by
  cases removed : removeReservation stage state.active with
  | none => simp [finish, removed] at settled
  | some pair =>
    rcases pair with ⟨reservation, remaining⟩
    simp [finish, removed] at settled
    subst next
    simp

structure Action where
  stage : Nat
  reserve : Option Nat
  fresh : Option Bool
  success : Option Bool
  deriving Lean.FromJson

structure Scenario where
  limits : Limits
  actions : List Action
  deriving Lean.FromJson

def applyAction (limits : Limits) (state : State) (action : Action) : Option State :=
  match action.reserve with
  | some cost => tryStart limits state action.stage cost (action.fresh.getD true)
  | none => finish state action.stage (action.success.getD false)

def run (limits : Limits) (state : State) : List Action → List (Option State)
  | [] => []
  | action :: remaining =>
    let update := applyAction limits state action
    update :: run limits (update.getD state) remaining

def withinLimits (limits : Limits) (state : State) : Prop :=
  state.active.length ≤ limits.slots ∧ state.spent + state.reserved ≤ limits.budget

theorem action_preserves_bounds (limits : Limits) (state next : State) (action : Action)
    (before : withinLimits limits state) (updated : applyAction limits state action = some next) :
    withinLimits limits next := by
  cases cost : action.reserve with
  | none =>
    have settled := finish_keeps_accounted_cost state next action.stage (action.success.getD false)
      (by simpa [applyAction, cost] using updated)
    obtain ⟨priorSlots, priorBudget⟩ := before
    obtain ⟨sameCost, freedSlot⟩ := settled
    exact ⟨by omega, by omega⟩
  | some costValue =>
    exact tryStart_respects_limits limits state next action.stage costValue (action.fresh.getD true)
      (by simpa [applyAction, cost] using updated)

theorem run_preserves_bounds (limits : Limits) (state next : State) (actions : List Action)
    (initial : withinLimits limits state) (reached : some next ∈ run limits state actions) :
    withinLimits limits next := by
  induction actions generalizing state with
  | nil => simp [run] at reached
  | cons action rest inductionHypothesis =>
    simp only [run, List.mem_cons] at reached
    rcases reached with updated | later
    · exact action_preserves_bounds limits state next action initial updated.symm
    · apply inductionHypothesis _ _ later
      cases updated : applyAction limits state action with
      | none => simpa [updated] using initial
      | some result =>
        simpa [updated] using action_preserves_bounds limits state result action initial updated

end Swarm

def main : IO Unit := do
  let input ← IO.getStdin
  let output ← IO.getStdout
  repeat
    let line ← input.getLine
    if line.isEmpty then break
    match (Lean.Json.parse line >>= Lean.fromJson? : Except String Swarm.Scenario) with
    | .error message => throw (IO.userError message)
    | .ok scenario => output.putStrLn (Lean.toJson (Swarm.run scenario.limits {} scenario.actions)).compress
