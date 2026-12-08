export type ConflictAction = "yes" | "no" | "yesAll" | "cancel";

export type ConflictDecision = {
  overwrite: string[];
  skip: string[];
};

export type ConflictState = {
  queue: string[];
  index: number;
  overwrite: string[];
  skip: string[];
};

export type ConflictStep =
  | { done: true; decision: ConflictDecision | null }
  | { done: false; state: ConflictState };

export const applyConflictAction = (
  state: ConflictState,
  action: ConflictAction,
): ConflictStep => {
  if (action === "cancel") return { done: true, decision: null };
  if (action === "yesAll") {
    return {
      done: true,
      decision: {
        overwrite: [...state.overwrite, ...state.queue.slice(state.index)],
        skip: state.skip,
      },
    };
  }

  const path = state.queue[state.index];
  if (!path) {
    return {
      done: true,
      decision: { overwrite: state.overwrite, skip: state.skip },
    };
  }

  const next: ConflictState = {
    ...state,
    index: state.index + 1,
    overwrite: action === "yes" ? [...state.overwrite, path] : state.overwrite,
    skip: action === "no" ? [...state.skip, path] : state.skip,
  };

  if (next.index >= state.queue.length) {
    return {
      done: true,
      decision: { overwrite: next.overwrite, skip: next.skip },
    };
  }
  return { done: false, state: next };
};
