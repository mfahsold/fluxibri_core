import Lean

/- A specification of metered admission in powergate/policy.py (including
   M2 /energy v2 green-grid signals, CO2 veto, and stale fail-closed rules).
   The caller supplies surplus, thresholds, and green-grid values in integer
   units. Battery and tariff flags represent the remaining interactive
   exceptions. -/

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

structure GreenGridPolicy where
  allowGreenGrid : Bool
  minRenewablePct : Int
  maxCo2 : Int
  maxPrice : Int
  deriving Lean.FromJson

structure GreenGridSignal where
  renewablePct : Option Int
  co2 : Option Int
  surplusPrice : Option Int
  deriving Lean.FromJson

def greenGridPositive (gp : GreenGridPolicy) (gs : GreenGridSignal) : Bool :=
  (match gs.renewablePct with
    | some r => decide (gp.minRenewablePct ≤ r)
    | none => false) ||
  (match gs.surplusPrice with
    | some p => decide (p ≤ gp.maxPrice)
    | none => false)

def greenGridCo2Ok (gp : GreenGridPolicy) (gs : GreenGridSignal) : Bool :=
  match gs.co2 with
  | some c => decide (c ≤ gp.maxCo2)
  | none => true

def greenGridAllowed (gp : GreenGridPolicy) (gs : GreenGridSignal) : Bool :=
  gp.allowGreenGrid && greenGridPositive gp gs && greenGridCo2Ok gp gs

def interactiveFresh (thresholds : Thresholds) (surplus : Int)
    (battery : Bool) (gp : GreenGridPolicy) (gs : GreenGridSignal)
    (tariff : Bool) : TextTier :=
  if thresholds.batch ≤ surplus then .batch
  else if thresholds.large ≤ surplus then .large
  else if thresholds.small ≤ surplus then .small
  else if battery || greenGridAllowed gp gs || tariff then .small
  else .idle

def interactive (thresholds : Thresholds) (surplus : Int)
    (battery : Bool) (gp : GreenGridPolicy) (gs : GreenGridSignal)
    (tariff : Bool) (stale : Bool) : TextTier :=
  match stale with
  | true => .idle
  | false => interactiveFresh thresholds surplus battery gp gs tariff

def background (thresholds : Thresholds) (surplus : Int) (stale : Bool) : TextTier :=
  match stale with
  | true => .idle
  | false => if thresholds.batch ≤ surplus then .batch else .idle

def visionAllowed (thresholds : Thresholds) (surplus : Int) (stale : Bool) : Bool :=
  match stale with
  | true => false
  | false => decide (thresholds.vision ≤ surplus)

def voiceAllowed (thresholds : Thresholds) (surplus : Int) (stale : Bool) : Bool :=
  match stale with
  | true => false
  | false => decide (thresholds.voice ≤ surplus ∧ thresholds.voiceDraw ≤ surplus)

theorem background_batch_threshold (thresholds : Thresholds) (surplus : Int) :
    background thresholds surplus false = .batch ↔ thresholds.batch ≤ surplus := by
  by_cases covers : thresholds.batch ≤ surplus <;> simp [background, covers]

theorem vision_requires_surplus (thresholds : Thresholds) (surplus : Int) :
    visionAllowed thresholds surplus false = true ↔ thresholds.vision ≤ surplus := by
  simp [visionAllowed]

theorem voice_requires_both_bounds (thresholds : Thresholds) (surplus : Int) :
    voiceAllowed thresholds surplus false = true ↔
      thresholds.voice ≤ surplus ∧ thresholds.voiceDraw ≤ surplus := by
  simp [voiceAllowed]

theorem green_grid_requires_opt_in (gp : GreenGridPolicy) (gs : GreenGridSignal)
    (disabled : gp.allowGreenGrid = false) :
    greenGridAllowed gp gs = false := by
  simp [greenGridAllowed, disabled]

theorem green_grid_requires_positive_signal (gp : GreenGridPolicy) (gs : GreenGridSignal)
    (noRen : gs.renewablePct = none) (noPrice : gs.surplusPrice = none) :
    greenGridAllowed gp gs = false := by
  simp [greenGridAllowed, greenGridPositive, noRen, noPrice]

theorem green_grid_co2_veto (gp : GreenGridPolicy) (gs : GreenGridSignal) (c : Int)
    (hasCo2 : gs.co2 = some c) (dirty : gp.maxCo2 < c) :
    greenGridAllowed gp gs = false := by
  have notOk : ¬ c ≤ gp.maxCo2 := by omega
  simp [greenGridAllowed, greenGridCo2Ok, hasCo2, notOk]

theorem interactive_co2_veto_refuses_dirty_grid (thresholds : Thresholds) (surplus : Int)
    (ordered : thresholds.small ≤ thresholds.large ∧ thresholds.large ≤ thresholds.batch)
    (below : surplus < thresholds.small)
    (gp : GreenGridPolicy) (gs : GreenGridSignal) (c : Int)
    (hasCo2 : gs.co2 = some c) (dirty : gp.maxCo2 < c) :
    interactive thresholds surplus false gp gs false false = .idle := by
  have notBatch : ¬ thresholds.batch ≤ surplus := by omega
  have notLarge : ¬ thresholds.large ≤ surplus := by omega
  have notSmall : ¬ thresholds.small ≤ surplus := by omega
  have veto : greenGridAllowed gp gs = false := green_grid_co2_veto gp gs c hasCo2 dirty
  simp [interactive, interactiveFresh, notBatch, notLarge, notSmall, veto]

theorem green_grid_admits_small_when_clean (thresholds : Thresholds) (surplus : Int)
    (ordered : thresholds.small ≤ thresholds.large ∧ thresholds.large ≤ thresholds.batch)
    (below : surplus < thresholds.small)
    (gp : GreenGridPolicy) (gs : GreenGridSignal)
    (admitted : greenGridAllowed gp gs = true) :
    interactive thresholds surplus false gp gs false false = .small := by
  have notBatch : ¬ thresholds.batch ≤ surplus := by omega
  have notLarge : ¬ thresholds.large ≤ surplus := by omega
  have notSmall : ¬ thresholds.small ≤ surplus := by omega
  simp [interactive, interactiveFresh, notBatch, notLarge, notSmall, admitted]

theorem stale_fails_closed (thresholds : Thresholds) (surplus : Int)
    (battery : Bool) (gp : GreenGridPolicy) (gs : GreenGridSignal) (tariff : Bool) :
    interactive thresholds surplus battery gp gs tariff true = .idle ∧
    background thresholds surplus true = .idle ∧
    visionAllowed thresholds surplus true = false ∧
    voiceAllowed thresholds surplus true = false := by
  simp [interactive, background, visionAllowed, voiceAllowed]

theorem interactive_monotone (thresholds : Thresholds) (before after : Int)
    (battery : Bool) (gp : GreenGridPolicy) (gs : GreenGridSignal)
    (tariff stale : Bool) (grows : before ≤ after) :
    (interactive thresholds before battery gp gs tariff stale).rank ≤
      (interactive thresholds after battery gp gs tariff stale).rank := by
  cases stale with
  | true => simp [interactive]
  | false =>
    by_cases batchBefore : thresholds.batch ≤ before <;>
      by_cases batchAfter : thresholds.batch ≤ after <;>
      by_cases largeBefore : thresholds.large ≤ before <;>
      by_cases largeAfter : thresholds.large ≤ after <;>
      by_cases smallBefore : thresholds.small ≤ before <;>
      by_cases smallAfter : thresholds.small ≤ after <;>
      by_cases exception : (battery || greenGridAllowed gp gs || tariff) = true <;>
        simp only [interactive, interactiveFresh, batchBefore, batchAfter, largeBefore, largeAfter,
          smallBefore, smallAfter, exception, if_true, if_false, TextTier.rank] <;>
        simp <;> omega

theorem interactive_exceptions_at_most_small (thresholds : Thresholds) (surplus : Int)
    (ordered : thresholds.small ≤ thresholds.large ∧ thresholds.large ≤ thresholds.batch)
    (below : surplus < thresholds.small)
    (battery : Bool) (gp : GreenGridPolicy) (gs : GreenGridSignal)
    (tariff stale : Bool) :
    (interactive thresholds surplus battery gp gs tariff stale).rank ≤ TextTier.small.rank := by
  cases stale with
  | true => simp [interactive, TextTier.rank]
  | false =>
    have notBatch : ¬ thresholds.batch ≤ surplus := by omega
    have notLarge : ¬ thresholds.large ≤ surplus := by omega
    have notSmall : ¬ thresholds.small ≤ surplus := by omega
    simp [interactive, interactiveFresh, notBatch, notLarge, notSmall]
    split <;> simp [TextTier.rank]

structure Case where
  thresholds : Thresholds
  surplus : Int
  battery : Bool
  greenGridPolicy : GreenGridPolicy
  greenGridSignal : GreenGridSignal
  tariff : Bool
  stale : Bool
  deriving Lean.FromJson

def outcomes (item : Case) : Array Nat :=
  #[ (interactive item.thresholds item.surplus item.battery
        item.greenGridPolicy item.greenGridSignal item.tariff item.stale).rank
   , (background item.thresholds item.surplus item.stale).rank
   , if visionAllowed item.thresholds item.surplus item.stale then 1 else 0
   , if voiceAllowed item.thresholds item.surplus item.stale then 1 else 0 ]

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
