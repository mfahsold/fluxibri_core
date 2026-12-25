import Lean

/- Formal specification and proofs for dynamic multi-node fleet arbitration in
   powergate/fleet_scheduler.py.

   Non-master nodes are never statically reserved for a single role: any node
   may join or drop out at runtime and expose every capability its hardware
   supports. Safety (online, capability, slot bounds, dynamic voice yield,
   exclusive image arbitration, metered power budgets) and heuristic optimality
   (load spread, warm/on-demand spill, latency, energy) are proved directly for
   arbitrary dynamic worker lists. -/

namespace FleetDispatch

structure Worker where
  id : Nat
  hostGroup : Nat
  capabilityOk : Bool := true
  online : Bool := true
  activeSlots : Nat := 0
  maxSlots : Nat := 1
  drawW : Nat := 0
  additionalW : Nat := 0
  onDemand : Bool := false
  backendRunning : Bool := false
  hostImageBusy : Bool := false
  hostVoiceYield : Bool := false
  hostAnyBusy : Bool := false
  qualityRank : Nat := 0
  latencyBucket : Nat := 0
  deriving Lean.FromJson, DecidableEq

structure DispatchRequest where
  isImage : Bool := false
  metered : Bool := false
  single : Bool := false
  availableW : Nat := 0
  reservedW : Nat := 0
  anyActive : Bool := false
  ordered : Bool := false
  deriving Lean.FromJson, DecidableEq

def eligible (req : DispatchRequest) (w : Worker) : Prop :=
  w.capabilityOk = true ∧
  w.online = true ∧
  (w.maxSlots = 0 ∨ w.activeSlots < w.maxSlots) ∧
  (if req.isImage then w.hostAnyBusy = false
   else w.hostImageBusy = false ∧ w.hostVoiceYield = false) ∧
  (req.metered = false ∨
   (if req.single then req.anyActive = false
    else req.reservedW + w.additionalW ≤ req.availableW))

instance (req : DispatchRequest) (w : Worker) : Decidable (eligible req w) := by
  unfold eligible
  infer_instance

/-- Lexicographic list of natural numbers representing the exact heuristic
    dispatch cost (smaller is better). -/
abbrev Score := List Nat

def scoreLt : Score → Score → Bool
  | [], [] => false
  | [], _ :: _ => true
  | _ :: _, [] => false
  | x :: xs, y :: ys =>
    if x < y then true
    else if y < x then false
    else scoreLt xs ys

def scoreLe (a b : Score) : Prop := scoreLt b a = false

theorem scoreLe_refl (a : Score) : scoreLe a a := by
  induction a with
  | nil => rfl
  | cons x xs ih =>
    unfold scoreLe scoreLt
    simp [Nat.lt_irrefl]
    exact ih

theorem scoreLt_imp_le {a b : Score} (h : scoreLt a b = true) : scoreLe a b := by
  induction a generalizing b with
  | nil =>
    cases b with
    | nil => simp [scoreLt] at h
    | cons y ys => rfl
  | cons x xs ih =>
    cases b with
    | nil => simp [scoreLt] at h
    | cons y ys =>
      unfold scoreLe
      unfold scoreLt at h ⊢
      by_cases hxy : x < y
      · have hyx : ¬ y < x := by omega
        simp [hyx, hxy]
      · by_cases hyx : y < x
        · simp [hxy, hyx] at h
        · simp [hxy, hyx] at h ⊢
          exact ih h

theorem scoreLe_trans {a b c : Score} (hab : scoreLe a b) (hbc : scoreLe b c) : scoreLe a c := by
  induction a generalizing b c with
  | nil =>
    cases c with
    | nil => rfl
    | cons z zs => rfl
  | cons x xs ih =>
    cases b with
    | nil => simp [scoreLe, scoreLt] at hab
    | cons y ys =>
      cases c with
      | nil => simp [scoreLe, scoreLt] at hbc
      | cons z zs =>
        unfold scoreLe scoreLt at hab hbc ⊢
        by_cases hyx : y < x
        · simp [hyx] at hab
        · by_cases hzy : z < y
          · simp [hzy] at hbc
          · by_cases hzx : z < x
            · omega
            · by_cases hxz : x < z
              · simp [hzx, hxz]
              · have hxy : ¬ x < y := by omega
                have hyz : ¬ y < z := by omega
                simp [hyx, hxy] at hab
                simp [hzy, hyz] at hbc
                simp [hzx, hxz]
                exact ih hab hbc

def score (req : DispatchRequest) (w : Worker) : Score :=
  let loadPct := if w.maxSlots = 0 then 0 else (w.activeSlots * 1000) / w.maxSlots
  let coldFlag := if w.onDemand && !w.backendRunning && w.activeSlots == 0 then 1 else 0
  let siblingBusy := if w.onDemand && w.activeSlots == 0 && w.hostAnyBusy then 2 else 0
  let hostRank := siblingBusy + coldFlag
  if req.ordered then
    [hostRank, loadPct, w.qualityRank, w.latencyBucket, 0, 0, 0, w.id]
  else
    let wakeFlag := if w.activeSlots > 0 || w.backendRunning then 0 else 1
    [hostRank, loadPct, w.latencyBucket, wakeFlag, w.additionalW, w.drawW, w.qualityRank, w.id]

def pickBetter (req : DispatchRequest) (best : Option Worker) (w : Worker) : Option Worker :=
  if eligible req w then
    match best with
    | none => some w
    | some current =>
      if scoreLt (score req w) (score req current) then some w else some current
  else best

def selectAux (req : DispatchRequest) (best : Option Worker) : List Worker → Option Worker
  | [] => best
  | w :: rest => selectAux req (pickBetter req best w) rest

def selectWorker (req : DispatchRequest) (workers : List Worker) : Option Worker :=
  selectAux req none workers

private theorem pickBetter_preserves (req : DispatchRequest) (best : Option Worker) (w : Worker)
    (inv : ∀ b, best = some b → eligible req b) :
    ∀ b, pickBetter req best w = some b → eligible req b := by
  intro b hb
  unfold pickBetter at hb
  by_cases he : eligible req w
  · simp [he] at hb
    cases best with
    | none =>
      simp at hb
      exact hb ▸ he
    | some current =>
      simp at hb
      by_cases hlt : scoreLt (score req w) (score req current) = true
      · simp [hlt] at hb
        exact hb ▸ he
      · simp [hlt] at hb
        exact hb ▸ inv current rfl
  · simp [he] at hb
    exact inv b hb

private theorem selectAux_eligible (req : DispatchRequest) (best : Option Worker)
    (workers : List Worker) (inv : ∀ b, best = some b → eligible req b) :
    ∀ chosen, selectAux req best workers = some chosen → eligible req chosen := by
  induction workers generalizing best with
  | nil =>
    intro chosen h
    exact inv chosen h
  | cons w rest ih =>
    intro chosen h
    exact ih (pickBetter req best w) (pickBetter_preserves req best w inv) chosen h

theorem selectWorker_eligible (req : DispatchRequest) (workers : List Worker) (chosen : Worker)
    (h : selectWorker req workers = some chosen) :
    eligible req chosen :=
  selectAux_eligible req none workers (fun _ hb => by simp at hb) chosen h

theorem selectWorker_never_offline (req : DispatchRequest) (workers : List Worker) (w : Worker)
    (hoff : w.online = false) :
    selectWorker req workers ≠ some w := by
  intro h
  have he := selectWorker_eligible req workers w h
  rcases he with ⟨_, hon, _⟩
  rw [hoff] at hon
  contradiction

theorem selectWorker_respects_capability (req : DispatchRequest) (workers : List Worker)
    (w : Worker) (hcap : w.capabilityOk = false) :
    selectWorker req workers ≠ some w := by
  intro h
  have he := selectWorker_eligible req workers w h
  rcases he with ⟨hc, _⟩
  rw [hcap] at hc
  contradiction

theorem selectWorker_respects_slots (req : DispatchRequest) (workers : List Worker)
    (chosen : Worker) (h : selectWorker req workers = some chosen) :
    chosen.maxSlots = 0 ∨ chosen.activeSlots + 1 ≤ chosen.maxSlots := by
  have he := selectWorker_eligible req workers chosen h
  rcases he with ⟨_, _, hslot, _⟩
  rcases hslot with hzero | hlt
  · exact Or.inl hzero
  · exact Or.inr (by omega)

theorem selectWorker_respects_voice_yield (req : DispatchRequest) (workers : List Worker)
    (chosen : Worker) (hnotImg : req.isImage = false)
    (h : selectWorker req workers = some chosen) :
    chosen.hostVoiceYield = false ∧ chosen.hostImageBusy = false := by
  have he := selectWorker_eligible req workers chosen h
  rcases he with ⟨_, _, _, harb, _⟩
  simp [hnotImg] at harb
  exact ⟨harb.2, harb.1⟩

theorem selectWorker_respects_image_exclusivity (req : DispatchRequest) (workers : List Worker)
    (chosen : Worker) (hImg : req.isImage = true)
    (h : selectWorker req workers = some chosen) :
    chosen.hostAnyBusy = false := by
  have he := selectWorker_eligible req workers chosen h
  rcases he with ⟨_, _, _, harb, _⟩
  simp [hImg] at harb
  exact harb

theorem selectWorker_respects_power (req : DispatchRequest) (workers : List Worker)
    (chosen : Worker) (hmet : req.metered = true)
    (h : selectWorker req workers = some chosen) :
    (req.single = true → req.anyActive = false) ∧
    (req.single = false → req.reservedW + chosen.additionalW ≤ req.availableW) := by
  have he := selectWorker_eligible req workers chosen h
  rcases he with ⟨_, _, _, _, hpow⟩
  simp [hmet] at hpow
  constructor
  · intro hsingle
    simp [hsingle] at hpow
    exact hpow
  · intro hnotSingle
    simp [hnotSingle] at hpow
    exact hpow

private theorem pickBetter_some (req : DispatchRequest) (best : Option Worker) (w : Worker)
    (h : best.isSome = true ∨ eligible req w) :
    (pickBetter req best w).isSome = true := by
  unfold pickBetter
  by_cases he : eligible req w
  · simp [he]
    cases best with
    | none => rfl
    | some current =>
      by_cases hlt : scoreLt (score req w) (score req current) = true <;> simp [hlt]
  · simp [he]
    exact h.resolve_right he

private theorem selectAux_some_of_best (req : DispatchRequest) (best : Option Worker)
    (workers : List Worker) (h : best.isSome = true) :
    (selectAux req best workers).isSome = true := by
  induction workers generalizing best with
  | nil => exact h
  | cons w rest ih =>
    exact ih (pickBetter req best w) (pickBetter_some req best w (Or.inl h))

private theorem selectAux_complete (req : DispatchRequest) (best : Option Worker)
    (workers : List Worker) (h : ∃ w ∈ workers, eligible req w) :
    (selectAux req best workers).isSome = true := by
  induction workers generalizing best with
  | nil =>
    rcases h with ⟨_, hm, _⟩
    simp at hm
  | cons w rest ih =>
    rcases h with ⟨x, hm, hx⟩
    simp only [List.mem_cons] at hm
    rcases hm with rfl | hrest
    · exact selectAux_some_of_best req (pickBetter req best x) rest
        (pickBetter_some req best x (Or.inr hx))
    · exact ih (pickBetter req best w) ⟨x, hrest, hx⟩

theorem selectWorker_complete (req : DispatchRequest) (workers : List Worker)
    (h : ∃ w ∈ workers, eligible req w) :
    (selectWorker req workers).isSome = true :=
  selectAux_complete req none workers h

private theorem pickBetter_le_best (req : DispatchRequest) (current next : Worker) (w : Worker)
    (h : pickBetter req (some current) w = some next) :
    scoreLe (score req next) (score req current) := by
  unfold pickBetter at h
  by_cases he : eligible req w
  · simp [he] at h
    by_cases hlt : scoreLt (score req w) (score req current) = true
    · simp [hlt] at h
      subst h
      exact scoreLt_imp_le hlt
    · simp [hlt] at h
      subst h
      exact scoreLe_refl _
  · simp [he] at h
    subst h
    exact scoreLe_refl _

private theorem pickBetter_le_new (req : DispatchRequest) (best : Option Worker) (w next : Worker)
    (he : eligible req w) (h : pickBetter req best w = some next) :
    scoreLe (score req next) (score req w) := by
  unfold pickBetter at h
  simp [he] at h
  cases best with
  | none =>
    simp at h
    subst h
    exact scoreLe_refl _
  | some current =>
    simp at h
    by_cases hlt : scoreLt (score req w) (score req current) = true
    · simp [hlt] at h
      subst h
      exact scoreLe_refl _
    · simp [hlt] at h
      subst h
      exact Bool.eq_false_iff.mpr hlt

private theorem selectAux_le_best (req : DispatchRequest) (current chosen : Worker)
    (workers : List Worker) (h : selectAux req (some current) workers = some chosen) :
    scoreLe (score req chosen) (score req current) := by
  induction workers generalizing current with
  | nil =>
    simp [selectAux] at h
    subst h
    exact scoreLe_refl _
  | cons w rest ih =>
    simp [selectAux] at h
    cases hpb : pickBetter req (some current) w with
    | none =>
      have hs := pickBetter_some req (some current) w (Or.inl rfl)
      rw [hpb] at hs
      simp at hs
    | some mid =>
      rw [hpb] at h
      exact scoreLe_trans (ih mid h) (pickBetter_le_best req current mid w hpb)

private theorem selectAux_optimal (req : DispatchRequest) (best : Option Worker)
    (workers : List Worker) (chosen : Worker)
    (h : selectAux req best workers = some chosen) :
    ∀ w ∈ workers, eligible req w → scoreLe (score req chosen) (score req w) := by
  induction workers generalizing best with
  | nil =>
    intro w hm
    simp at hm
  | cons x rest ih =>
    intro w hm hw
    simp [selectAux] at h
    simp only [List.mem_cons] at hm
    rcases hm with rfl | hrest
    · cases hpb : pickBetter req best w with
      | none =>
        have hs := pickBetter_some req best w (Or.inr hw)
        rw [hpb] at hs
        simp at hs
      | some mid =>
        rw [hpb] at h
        exact scoreLe_trans (selectAux_le_best req mid chosen rest h)
          (pickBetter_le_new req best w mid hw hpb)
    · exact ih (pickBetter req best x) h w hrest hw

theorem selectWorker_optimal (req : DispatchRequest) (workers : List Worker) (chosen : Worker)
    (h : selectWorker req workers = some chosen) :
    ∀ w ∈ workers, eligible req w → scoreLe (score req chosen) (score req w) :=
  selectAux_optimal req none workers chosen h

private theorem selectAux_mem (req : DispatchRequest) (best : Option Worker)
    (workers : List Worker) (chosen : Worker)
    (h : selectAux req best workers = some chosen) :
    (best = some chosen) ∨ chosen ∈ workers := by
  induction workers generalizing best with
  | nil =>
    exact Or.inl h
  | cons w rest ih =>
    simp [selectAux] at h
    rcases ih (pickBetter req best w) h with hpb | hrest
    · unfold pickBetter at hpb
      by_cases he : eligible req w
      · simp [he] at hpb
        cases best with
        | none =>
          simp at hpb
          exact Or.inr (by simp [hpb])
        | some current =>
          simp at hpb
          by_cases hlt : scoreLt (score req w) (score req current) = true
          · simp [hlt] at hpb; exact Or.inr (by simp [hpb])
          · simp [hlt] at hpb; exact Or.inl (by simp [hpb])
      · simp [he] at hpb
        exact Or.inl hpb
    · exact Or.inr (List.mem_cons_of_mem w hrest)

theorem selectWorker_mem (req : DispatchRequest) (workers : List Worker) (chosen : Worker)
    (h : selectWorker req workers = some chosen) :
    chosen ∈ workers := by
  rcases selectAux_mem req none workers chosen h with hnone | hmem
  · simp at hnone
  · exact hmem

/-- Dynamic node join theorem: adding ANY new worker to the fleet never turns
    a solvable dispatch into a failure, and never worsens the optimal score. -/
theorem node_join_preserves_and_improves (req : DispatchRequest) (wNew : Worker)
    (workers : List Worker) (oldChosen : Worker)
    (hOld : selectWorker req workers = some oldChosen) :
    ∃ chosen, selectWorker req (wNew :: workers) = some chosen ∧
      scoreLe (score req chosen) (score req oldChosen) := by
  have hMem : oldChosen ∈ wNew :: workers :=
    List.mem_cons_of_mem wNew (selectWorker_mem req workers oldChosen hOld)
  have hElig : eligible req oldChosen :=
    selectWorker_eligible req workers oldChosen hOld
  have hSome := selectWorker_complete req (wNew :: workers) ⟨oldChosen, hMem, hElig⟩
  cases hRes : selectWorker req (wNew :: workers) with
  | none =>
    rw [hRes] at hSome
    simp at hSome
  | some chosen =>
    exact ⟨chosen, rfl, selectWorker_optimal req (wNew :: workers) chosen hRes oldChosen hMem hElig⟩

/-- Dynamic node drop theorem: when any subset of nodes disappears or goes
    offline, dispatch remains solvable and optimal across all remaining nodes
    as long as at least one eligible worker remains. -/
theorem node_drop_graceful (req : DispatchRequest) (remaining : List Worker)
    (hRemain : ∃ w ∈ remaining, eligible req w) :
    ∃ chosen, selectWorker req remaining = some chosen ∧
      eligible req chosen ∧
      ∀ w ∈ remaining, eligible req w → scoreLe (score req chosen) (score req w) := by
  have hSome := selectWorker_complete req remaining hRemain
  cases hRes : selectWorker req remaining with
  | none =>
    rw [hRes] at hSome
    simp at hSome
  | some chosen =>
    exact ⟨chosen, rfl,
      selectWorker_eligible req remaining chosen hRes,
      selectWorker_optimal req remaining chosen hRes⟩

/- Dynamic auto-concurrency scaling across arbitrary 1..N nodes. -/

def workerFreeSlots (includeOnDemand : Bool) (w : Worker) : Nat :=
  if !w.capabilityOk || !w.online || w.hostImageBusy || w.hostVoiceYield then 0
  else if w.onDemand && !includeOnDemand then 0
  else if w.maxSlots = 0 then 1
  else w.maxSlots - w.activeSlots

def totalFreeSlots (includeOnDemand : Bool) (workers : List Worker) : Nat :=
  (workers.map (workerFreeSlots includeOnDemand)).sum

def autoConcurrency (includeOnDemand : Bool) (workers : List Worker) (maxCap : Nat) : Nat :=
  if maxCap = 0 then 0
  else min maxCap (max 1 (totalFreeSlots includeOnDemand workers))

theorem autoConcurrency_bounds (includeOnDemand : Bool) (workers : List Worker)
    (maxCap : Nat) (hCap : 0 < maxCap) :
    1 ≤ autoConcurrency includeOnDemand workers maxCap ∧
    autoConcurrency includeOnDemand workers maxCap ≤ maxCap := by
  have hne : maxCap ≠ 0 := by omega
  simp [autoConcurrency, hne]
  omega

theorem autoConcurrency_join_monotone (includeOnDemand : Bool) (wNew : Worker)
    (workers : List Worker) (maxCap : Nat) :
    autoConcurrency includeOnDemand workers maxCap ≤
    autoConcurrency includeOnDemand (wNew :: workers) maxCap := by
  by_cases hCap : maxCap = 0
  · simp [autoConcurrency, hCap]
  · unfold autoConcurrency totalFreeSlots
    simp [hCap]
    omega

structure Case where
  request : DispatchRequest
  workers : List Worker
  maxCap : Nat := 8
  includeOnDemand : Bool := true
  deriving Lean.FromJson

structure Outcome where
  selected : Option Nat
  autoWorkers : Nat
  deriving Lean.ToJson

def evaluate (c : Case) : Outcome :=
  { selected := (selectWorker c.request c.workers).map Worker.id
    autoWorkers := autoConcurrency c.includeOnDemand c.workers c.maxCap }

end FleetDispatch

def main : IO Unit := do
  let input ← IO.getStdin
  let output ← IO.getStdout
  repeat
    let line ← input.getLine
    if line.isEmpty then break
    match (Lean.Json.parse line >>= Lean.fromJson? : Except String FleetDispatch.Case) with
    | .error message => throw (IO.userError message)
    | .ok item => output.putStrLn (Lean.toJson (FleetDispatch.evaluate item)).compress
