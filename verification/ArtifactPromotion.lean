import Lean

/- Safety specification for Unsloth artifact promotion and rollback in
   fluxibri/artifact_promotion.py.

   A promotion is allowed only when the manifest is valid, the runtime
   artifact was selected, the target runtime is supported, local file
   evidence matches the manifest, the operator confirmed, and any existing
   remote model has a verified backup. A rollback is allowed only with a
   verified backup, a supported target and explicit confirmation. -/

namespace ArtifactPromotion

structure PromotionInput where
  manifestValid : Bool
  artifactSelected : Bool
  targetSupported : Bool
  artifactVerified : Bool
  confirm : Bool
  remoteExists : Bool
  backupOk : Bool
  deriving Lean.FromJson, DecidableEq

structure RollbackInput where
  backupAvailable : Bool
  backupVerified : Bool
  targetSupported : Bool
  confirm : Bool
  deriving Lean.FromJson, DecidableEq

def promotionPrecondition (i : PromotionInput) : Bool :=
  i.manifestValid && i.artifactSelected && i.targetSupported &&
  i.artifactVerified && i.confirm && (!i.remoteExists || i.backupOk)

def rollbackPrecondition (i : RollbackInput) : Bool :=
  i.backupAvailable && i.backupVerified && i.targetSupported && i.confirm

def decidePromotion (i : PromotionInput) : String :=
  if promotionPrecondition i then "promote"
  else if !i.manifestValid then "refuse_invalid_manifest"
  else if !i.artifactSelected then "refuse_no_artifact"
  else if !i.targetSupported then "refuse_unsupported_target"
  else if !i.artifactVerified then "refuse_hash_mismatch"
  else if !i.confirm then "refuse_unconfirmed"
  else if i.remoteExists && !i.backupOk then "refuse_backup_failed"
  else "promote"

def decideRollback (i : RollbackInput) : String :=
  if rollbackPrecondition i then "rollback"
  else if !i.backupAvailable then "refuse_no_backup"
  else if !i.backupVerified then "refuse_backup_mismatch"
  else if !i.targetSupported then "refuse_unsupported_target"
  else if !i.confirm then "refuse_unconfirmed"
  else "rollback"

theorem promotion_requires_all (i : PromotionInput)
    (h : decidePromotion i = "promote") :
    i.manifestValid = true ∧ i.artifactSelected = true ∧
    i.targetSupported = true ∧ i.artifactVerified = true ∧
    i.confirm = true ∧ (i.remoteExists = false ∨ i.backupOk = true) := by
  cases hm : i.manifestValid <;> cases ha : i.artifactSelected <;>
    cases ht : i.targetSupported <;> cases hv : i.artifactVerified <;>
    cases hc : i.confirm <;> cases hr : i.remoteExists <;> cases hb : i.backupOk <;>
    simp_all [decidePromotion, promotionPrecondition]

theorem promotion_never_skips_backup (i : PromotionInput)
    (h : decidePromotion i = "promote") : i.remoteExists = true → i.backupOk = true := by
  have all := promotion_requires_all i h
  intro remote
  rcases all.2.2.2.2.2 with absent | backup
  · simp_all
  · exact backup

theorem rollback_requires_all (i : RollbackInput)
    (h : decideRollback i = "rollback") :
    i.backupAvailable = true ∧ i.backupVerified = true ∧
    i.targetSupported = true ∧ i.confirm = true := by
  cases ha : i.backupAvailable <;> cases hv : i.backupVerified <;>
    cases ht : i.targetSupported <;> cases hc : i.confirm <;>
    simp_all [decideRollback, rollbackPrecondition]

end ArtifactPromotion

def main : IO Unit := do
  let input ← IO.getStdin
  let output ← IO.getStdout
  repeat
    let line ← input.getLine
    if line.isEmpty then break
    match Lean.Json.parse line with
    | .error message => throw (IO.userError message)
    | .ok json =>
      if (json.getObjVal? "manifestValid").isOk then
        match (Lean.fromJson? json : Except String ArtifactPromotion.PromotionInput) with
        | .error message => throw (IO.userError message)
        | .ok item => output.putStrLn (Lean.toJson (ArtifactPromotion.decidePromotion item)).compress
      else
        match (Lean.fromJson? json : Except String ArtifactPromotion.RollbackInput) with
        | .error message => throw (IO.userError message)
        | .ok item => output.putStrLn (Lean.toJson (ArtifactPromotion.decideRollback item)).compress
