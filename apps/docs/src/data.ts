import dump from "../../../pkg/marisa/testdata/explain.json";

export type Node = (typeof dump.levels)[number]["nodes"][number];
export type Step = (typeof dump.lookups)[number]["steps"][number];
export type Lookup = (typeof dump.lookups)[number];

export const keys: string[] = dump.keys;
export const level0 = dump.levels[0];
export const nodes: Node[] = level0.nodes;
export const louds: string = level0.louds;
export const terminal: string = level0.terminal ?? "";
export const lookups: Lookup[] = dump.lookups;

export function lookup(key: string): Lookup {
  const l = lookups.find((x) => x.key === key);
  if (!l) throw new Error(`no traced lookup for ${key}`);
  return l;
}

/** Position of the k-th 0 (or 1) in bits, counted from 0. */
export function select(bits: string, bit: "0" | "1", k: number): number {
  let left = k;
  for (let i = 0; i < bits.length; i++) if (bits[i] === bit && left-- === 0) return i;
  throw new Error(`select${bit}(${k}) out of range`);
}

/** Ones in bits[0, i). */
export function rank1(bits: string, i: number): number {
  let r = 0;
  for (let j = 0; j < i; j++) if (bits[j] === "1") r++;
  return r;
}

/** The LOUDS bits of node v: after its 0-indexed v-th zero, through the next zero. */
export function group(v: number): [number, number] {
  const start = select(louds, "0", v) + 1;
  return [start, louds.indexOf("0", start)];
}
