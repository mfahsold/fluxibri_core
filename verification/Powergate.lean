import Lean

/- A specification of fresh, metered admission in powergate/policy.py.
   The caller supplies surplus and thresholds in the same integer unit.
   Battery and tariff flags represent the eligible interactive exceptions. -/

namespace Powergate

inductive TextTier where
  | idle | small | large | batch
  deriving DecidableEq

def TextTier.rank : TextTier → Nat
  | .idle => 0
  | .small => 1
  | .large => 2
  | .batch => 3

structure Thresholds where
  small : Int
  large : Int
  batch : Int
  vision : Int
  voice : Int
  voiceDraw : Int
  deriving Lean.FromJson

def interactive (thresholds : Thresholds) (surplus : Int)
    (battery tariff : Bool) : TextTier :=
  if thresholds.batch ≤ surplus then .batch
  else if thresholds.large ≤ surplus then .large
  else if thresholds.small ≤ surplus then .small
  else if battery || tariff then .small
  else .idle

def background (thresholds : Thresholds) (surplus : Int) : TextTier :=
  if thresholds.batch ≤ surplus then .batch else .idle

def visionAllowed (thresholds : Thresholds) (surplus : Int) : Bool :=
  decide (thresholds.vision ≤ surplus)

def voiceAllowed (thresholds : Thresholds) (surplus : Int) : Bool :=
  decide (thresholds.voice ≤ surplus ∧ thresholds.voiceDraw ≤ surplus)

theorem background_batch_threshold (thresholds : Thresholds) (surplus : Int) :
    background thresholds surplus = .batch ↔ thresholds.batch ≤ surplus := by
  by_cases covers : thresholds.batch ≤ surplus <;> simp [background, covers]

theorem vision_requires_surplus (thresholds : Thresholds) (surplus : Int) :
    visionAllowed thresholds surplus = true ↔ thresholds.vision ≤ surplus := by
  simp [visionAllowed]

theorem voice_requires_both_bounds (thresholds : Thresholds) (surplus : Int) :
    voiceAllowed thresholds surplus = true ↔
      thresholds.voice ≤ surplus ∧ thresholds.voiceDraw ≤ surplus := by
  simp [voiceAllowed]

theorem interactive_monotone (thresholds : Thresholds) (before after : Int)
    (battery tariff : Bool) (grows : before ≤ after) :
    (interactive thresholds before battery tariff).rank ≤
      (interactive thresholds after battery tariff).rank := by
  by_cases batchBefore : thresholds.batch ≤ before <;>
    by_cases batchAfter : thresholds.batch ≤ after <;>
    by_cases largeBefore : thresholds.large ≤ before <;>
    by_cases largeAfter : thresholds.large ≤ after <;>
    by_cases smallBefore : thresholds.small ≤ before <;>
    by_cases smallAfter : thresholds.small ≤ after <;>
    by_cases exception : (battery || tariff) = true <;>
      simp only [interactive, batchBefore, batchAfter, largeBefore, largeAfter,
        smallBefore, smallAfter, exception, if_true, if_false, TextTier.rank] <;>
      simp <;> omega

theorem interactive_exceptions_at_most_small (thresholds : Thresholds) (surplus : Int)
    (ordered : thresholds.small ≤ thresholds.large ∧ thresholds.large ≤ thresholds.batch)
    (below : surplus < thresholds.small) (battery tariff : Bool) :
    (interactive thresholds surplus battery tariff).rank ≤ TextTier.small.rank := by
  have notBatch : ¬ thresholds.batch ≤ surplus := by omega
  have notLarge : ¬ thresholds.large ≤ surplus := by omega
  have notSmall : ¬ thresholds.small ≤ surplus := by omega
  simp [interactive, notBatch, notLarge, notSmall]
  split <;> simp [TextTier.rank]

structure Case where
  thresholds : Thresholds
  surplus : Int
  battery : Bool
  tariff : Bool
  deriving Lean.FromJson

def outcomes (item : Case) : Array Nat :=
  #[ (interactive item.thresholds item.surplus item.battery item.tariff).rank
   , (background item.thresholds item.surplus).rank
   , if visionAllowed item.thresholds item.surplus then 1 else 0
   , if voiceAllowed item.thresholds item.surplus then 1 else 0 ]

end Powergate

namespace Harness

def route (floorLarge candidateLarge qualified : Bool) : Bool :=
  if !floorLarge && candidateLarge && qualified then true else floorLarge

theorem route_keeps_large (candidateLarge qualified : Bool) :
    route true candidateLarge qualified = true := by
  simp [route]

theorem route_abstains_without_evidence (floorLarge candidateLarge : Bool) :
    route floorLarge candidateLarge false = floorLarge := by
  cases floorLarge <;> cases candidateLarge <;> decide

def pack (budget : Nat) : List Nat → List Nat
  | [] => []
  | cost :: rest =>
    if cost ≤ budget then cost :: pack (budget - cost) rest else pack budget rest

theorem pack_within_budget (budget : Nat) (lines : List Nat) :
    (pack budget lines).sum ≤ budget := by
  induction lines generalizing budget with
  | nil => simp [pack]
  | cons cost rest ih =>
    by_cases fits : cost ≤ budget
    · have bounded := ih (budget - cost)
      simp [pack, fits]
      omega
    · simpa [pack, fits] using ih budget

theorem pack_skips_oversize (budget cost : Nat) (rest : List Nat) (oversize : budget < cost) :
    pack budget (cost :: rest) = pack budget rest := by
  simp [pack, Nat.not_le.mpr oversize]

structure Case where
  floorLarge : Bool
  candidateLarge : Bool
  qualified : Bool
  budget : Nat
  costs : List Nat
  deriving Lean.FromJson

def outcomes (item : Case) : List Nat :=
  (if route item.floorLarge item.candidateLarge item.qualified then 1 else 0) ::
    pack item.budget item.costs

end Harness

def main : IO Unit := do
  let input ← IO.getStdin
  let output ← IO.getStdout
  repeat
    let line ← input.getLine
    if line.isEmpty then break
    let decoded : Except String Lean.Json := Lean.Json.parse line
    match decoded with
    | .error message => throw (IO.userError message)
    | .ok json =>
      if (json.getObjVal? "floorLarge").isOk then
        match (Lean.fromJson? json : Except String Harness.Case) with
        | .error message => throw (IO.userError message)
        | .ok item => output.putStrLn (Lean.toJson (Harness.outcomes item)).compress
      else
        match (Lean.fromJson? json : Except String Powergate.Case) with
        | .error message => throw (IO.userError message)
        | .ok item => output.putStrLn (Lean.toJson (Powergate.outcomes item)).compress
