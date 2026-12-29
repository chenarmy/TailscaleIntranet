import { KIND_LABELS, type IntranetSystem, type SystemKind } from "../types";
import raw from "./systems.json";

function isKind(value: unknown): value is SystemKind {
  return typeof value === "string" && value in KIND_LABELS;
}

/**
 * 校验 `systems.json` 的每一项；不合法的条目会被跳过而不是让整个应用崩溃。
 */
export function loadSystems(input: unknown): IntranetSystem[] {
  if (!Array.isArray(input)) return [];
  return input.filter((item): item is IntranetSystem => {
    if (!item || typeof item !== "object") return false;
    const s = item as Record<string, unknown>;
    return (
      typeof s.id === "string" &&
      typeof s.name === "string" &&
      typeof s.ip === "string" &&
      isKind(s.kind) &&
      Array.isArray(s.ports)
    );
  });
}

/** 内网系统列表，来自 `src/config/systems.json`。 */
export const systems = loadSystems(raw);
