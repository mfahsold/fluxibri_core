import Lean

namespace ToolAccess

/-- Each bit represents membership in a set after resolving the catalog and
    evaluating the request, the workflow position and the actual arguments. -/
structure Action where
  available : Bool
  granted : Bool
  offered : Bool
  atNextStep : Bool
  validArguments : Bool
  outbound : Bool
  privateResult : Bool
  deriving Lean.FromJson

def allows (privateContext closed : Bool) (action : Action) : Bool :=
  action.available && action.granted && !closed &&
    !(privateContext && action.outbound) && action.offered &&
    action.atNextStep && action.validArguments

theorem narrowingGrant (action : Action) (privateContext closed narrowed : Bool)
    (subset : narrowed = true → action.granted = true)
    (accepted : allows privateContext closed { action with granted := narrowed } = true) :
    allows privateContext closed action = true := by
  cases h : narrowed with
  | false => simp [allows, h] at accepted
  | true => simpa [allows, h, subset h] using accepted

def execute (privateContext closed : Bool) : List Action → List Action
  | [] => []
  | action :: rest =>
    if allows privateContext closed action then
      action :: execute (privateContext || action.privateResult) closed rest
    else execute privateContext closed rest

theorem privateTraceHasNoOutbound (closed : Bool) (actions : List Action) :
    ∀ action ∈ execute true closed actions, action.outbound = false := by
  induction actions with
  | nil => simp [execute]
  | cons head rest ih =>
    simp only [execute, Bool.true_or]
    split
    next accepted =>
      intro action member
      rcases List.mem_cons.mp member with rfl | inRest
      · cases h : action.outbound with
        | false => rfl
        | true => simp [allows, h] at accepted
      · exact ih action inRest
    next => exact ih

theorem privateReadClosesSuffix (closed : Bool) (first : Action) (rest : List Action)
    (accepted : allows false closed first = true) (privateRead : first.privateResult = true) :
    execute false closed (first :: rest) = first :: execute true closed rest := by
  simp [execute, accepted, privateRead]

structure Case where
  privacy : Bool
  closed : Bool
  action : Action
  deriving Lean.FromJson

def outcome (json : Lean.Json) : Except String Bool := do
  let item ← (Lean.fromJson? json : Except String Case)
  pure (allows item.privacy item.closed item.action)

end ToolAccess

def main : IO Unit := do
  let input ← IO.getStdin
  let output ← IO.getStdout
  repeat
    let line ← input.getLine
    if line.isEmpty then break
    match (Lean.Json.parse line >>= ToolAccess.outcome) with
    | .error message => throw (IO.userError message)
    | .ok result => output.putStrLn (Lean.toJson result).compress
