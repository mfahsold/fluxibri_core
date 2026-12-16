import Lean

/- The evidence admitted to the memory context is selected from ordered,
   opened records. Costs are caller-supplied estimates. Timestamp units
   are arbitrary nonnegative integers on one shared scale. -/

namespace Memory

structure Candidate where
  id : Nat
  cost : Nat
  deriving Lean.FromJson, DecidableEq

def select (maxItems budget : Nat) : List Candidate → List Candidate
  | [] => []
  | item :: rest =>
    if maxItems = 0 ∨ budget = 0 then []
    else if item.cost ≤ budget then
      item :: select (maxItems - 1) (budget - item.cost) rest
    else select maxItems budget rest

theorem select_preserves_origin (item : Candidate) (maxItems budget : Nat)
    (candidates : List Candidate) (chosen : item ∈ select maxItems budget candidates) :
    item ∈ candidates := by
  induction candidates generalizing maxItems budget with
  | nil => simp [select] at chosen
  | cons head tail ih =>
    by_cases exhausted : maxItems = 0 ∨ budget = 0
    · simp [select, exhausted] at chosen
    by_cases fits : head.cost ≤ budget
    · have h : item = head ∨ item ∈ select (maxItems - 1) (budget - head.cost) tail := by
        simpa [select, exhausted, fits] using chosen
      exact List.mem_cons.mpr (h.imp id fun member => ih _ _ member)
    · have h : item ∈ select maxItems budget tail := by
        simpa [select, exhausted, fits] using chosen
      exact List.mem_cons.mpr (.inr (ih _ _ h))

theorem select_within_budget (maxItems budget : Nat) (candidates : List Candidate) :
    ((select maxItems budget candidates).map Candidate.cost).sum ≤ budget := by
  induction candidates generalizing maxItems budget with
  | nil => simp [select]
  | cons head tail ih =>
    by_cases exhausted : maxItems = 0 ∨ budget = 0
    · simp [select, exhausted]
    by_cases fits : head.cost ≤ budget
    · have bounded := ih (maxItems - 1) (budget - head.cost)
      simp [select, exhausted, fits]
      omega
    · simpa [select, exhausted, fits] using ih maxItems budget

theorem select_within_item_limit (maxItems budget : Nat) (candidates : List Candidate) :
    (select maxItems budget candidates).length ≤ maxItems := by
  induction candidates generalizing maxItems budget with
  | nil => simp [select]
  | cons head tail ih =>
    by_cases exhausted : maxItems = 0 ∨ budget = 0
    · simp [select, exhausted]
    by_cases fits : head.cost ≤ budget
    · have bounded := ih (maxItems - 1) (budget - head.cost)
      have hasSlot : maxItems ≠ 0 := fun empty => exhausted (.inl empty)
      simp [select, exhausted, fits]
      omega
    · simpa [select, exhausted, fits] using ih maxItems budget

theorem select_skips_oversize (item : Candidate) (maxItems budget : Nat)
    (rest : List Candidate) (oversize : budget < item.cost) :
    select maxItems budget (item :: rest) = select maxItems budget rest := by
  by_cases exhausted : maxItems = 0 ∨ budget = 0
  · cases rest <;> simp [select, exhausted]
  · simp [select, exhausted, Nat.not_le.mpr oversize]

def activeAt (start finish : Option Nat) (now : Nat) (historical : Bool) : Bool :=
  (match start with
    | none => !historical
    | some recorded => decide (recorded ≤ now)) &&
  (match finish with
    | none => true
    | some retired => decide (now < retired))

theorem active_at_known_interval (start finish now : Nat) (historical : Bool) :
    activeAt (some start) (some finish) now historical = true ↔ start ≤ now ∧ now < finish := by
  simp [activeAt]

theorem active_at_excludes_retired (start : Option Nat) (finish now : Nat)
    (historical : Bool) (expired : finish ≤ now) :
    activeAt start (some finish) now historical = false := by
  simp [activeAt, Nat.not_lt_of_ge expired]

theorem historical_read_requires_known_start (finish : Option Nat) (now : Nat) :
    activeAt none finish now true = false := by
  simp [activeAt]

structure PackingCase where
  candidates : List Candidate
  maxItems : Nat
  budget : Nat
  deriving Lean.FromJson

structure TemporalCase where
  start : Option Nat
  finish : Option Nat
  now : Nat
  historical : Bool
  deriving Lean.FromJson

def outcome (json : Lean.Json) : Except String Lean.Json := do
  if (json.getObjVal? "candidates").isOk then
    let item ← (Lean.fromJson? json : Except String PackingCase)
    pure (Lean.toJson ((select item.maxItems item.budget item.candidates).map Candidate.id))
  else
    let item ← (Lean.fromJson? json : Except String TemporalCase)
    pure (Lean.toJson (activeAt item.start item.finish item.now item.historical))

end Memory

def main : IO Unit := do
  let input ← IO.getStdin
  let output ← IO.getStdout
  repeat
    let line ← input.getLine
    if line.isEmpty then break
    match (Lean.Json.parse line >>= Memory.outcome) with
    | .error message => throw (IO.userError message)
    | .ok result => output.putStrLn result.compress
