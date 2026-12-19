import { Frames, Hi, type Frame } from "./Frames";
import { group, keys, lookup, louds, nodes, rank1, select, terminal, type Lookup } from "../data";

// Colour rule: white (focus) is where an operation starts or what select
// lands on, teal is what it finds, red is a refusal.
const W = 1000;
const TREE_TOP = 70;
const ROW = 105;
const CELL = 44;
const BITS_Y = 430;

// Tree layout: leaves spread evenly in depth-first order, parents centred
// over their children.
const kids = nodes.map((n) => nodes.filter((c) => c.parent === n.id).map((c) => c.id));
const depth: number[] = nodes.map(() => 0);
nodes.forEach((n) => n.parent >= 0 && (depth[n.id] = depth[n.parent] + 1));
const leaves: number[] = [];
(function dfs(v: number) {
  if (kids[v].length === 0) leaves.push(v);
  kids[v].forEach(dfs);
})(0);
const x: number[] = [];
leaves.forEach((v, i) => (x[v] = 120 + (i * (W - 240)) / Math.max(1, leaves.length - 1)));
(function place(v: number): number {
  if (kids[v].length) x[v] = kids[v].map(place).reduce((a, b) => a + b) / kids[v].length;
  return x[v];
})(0);
const y = (v: number) => TREE_TOP + depth[v] * ROW;
// Edge labels sit 60% of the way down their edge, where siblings are furthest apart.
const labelAt = (v: number) => {
  const p = nodes[v].parent;
  return { x: x[p] + 0.6 * (x[v] - x[p]), y: y(p) + 0.6 * (y(v) - y(p)) };
};

const row = (len: number) => {
  const x0 = (W - len * CELL) / 2;
  return { x0, at: (i: number) => x0 + i * CELL + CELL / 2 };
};
const bits = row(louds.length);
const term = row(terminal.length);

const byteOrder = [...keys].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0)); // the fixture is ASCII
const merge = lookup("lodash.merge");
const miss = lookup("lodash.mer");
const kidsStep = lookup("@babel/runtime").steps[1]; // the children of @babel/, found with select0
const kidsEnd = kidsStep.first + kidsStep.count - 1;
const parentOf = 5;
const parentOne = select(louds, "1", parentOf);
const parent = parentOne - parentOf - 1;
const mergeNode = merge.steps.at(-1)!.to;
const scopeEdge = nodes.find((n) => n.edge === "@babel/")!.id;

/** The words for a lookup's last step, from its stop reason. */
function verdict(l: Lookup): string {
  const s = l.steps.at(-1)!;
  if (l.stop === "found") return `node ${s.to} is marked: key ${l.keyId} = "${keys[l.keyId]}"`;
  if (l.stop === "no-child") return `no edge from node ${s.from} starts with "${s.byte}": not found`;
  if (l.stop === "not-terminal") return `node ${s.to} is not marked: not found`;
  const edge = nodes[s.to].edge;
  if (l.stop === "short") {
    const left = edge.length - s.consumed.length;
    return `the query ends ${left} byte${left === 1 ? "" : "s"} short of edge "${edge}": not found`;
  }
  return `edge "${edge}" differs at byte ${s.consumed.length + 1}: not found`;
}

const frames: Frame[] = [
  {
    caption: <>Six real npm package names, in byte order. A trie stores them by their shared prefixes.</>,
    alt: `The keys: ${byteOrder.join(", ")}.`,
    focus: W / 2,
  },
  {
    caption: (
      <>
        A Patricia trie: between branches and key ends, a chain of single-child nodes collapses into one edge, so{" "}
        <Hi>@babel/</Hi> is one edge, not seven.
      </>
    ),
    alt: `A tree: the root has edges @babel/, lodash and minimist; @babel/ leads to helpers, runtime and traverse; lodash leads to .merge.`,
    focus: labelAt(scopeEdge).x,
  },
  {
    caption: (
      <>
        Number the nodes <Hi>breadth first</Hi>: the root is 0, then each level left to right. Siblings sit in byte
        order.
      </>
    ),
    alt: `Nodes numbered breadth first: 0 the root; 1 @babel/, 2 lodash, 3 minimist; 4 helpers, 5 runtime, 6 traverse; 7 .merge.`,
    focus: x[0],
  },
  {
    caption: (
      <>
        <Hi>LOUDS</Hi> writes the shape as bits: <code>10</code> for a virtual parent of the root, then for each node in
        ID order a <code>1</code> per child and a <code>0</code>. {louds.length} bits hold the shape of the tree.
      </>
    ),
    alt: `LOUDS bits ${louds}: the root prefix 10, then node 0's 1110, node 1's 1110, node 2's 10, and a 0 for each of the leaves 3 to 7.`,
    focus: W / 2,
  },
  {
    caption: (
      <>
        Children of node {kidsStep.from}: <Hi tone="focus">select₀({kidsStep.from})</Hi> finds zero number{" "}
        {kidsStep.from}, counting from 0, at bit {kidsStep.select0}. The ones after it, up to the next zero, are its
        children: <Hi>nodes {kidsStep.first} to {kidsEnd}</Hi>. The first ID is {kidsStep.select0 + 1} −{" "}
        {kidsStep.from} − 1 = {kidsStep.first}.
      </>
    ),
    alt: `select0(${kidsStep.from}) is bit ${kidsStep.select0}; bits ${kidsStep.select0 + 1} to ${kidsStep.select0 + kidsStep.count} are ones, so node ${kidsStep.from}'s children are nodes ${kidsStep.first} to ${kidsEnd}.`,
    focus: bits.at(kidsStep.select0),
  },
  {
    caption: (
      <>
        Parent of node {parentOf}: <Hi tone="focus">select₁({parentOf})</Hi> finds its own one, at bit {parentOne}. The
        zeros before it, minus one, give <Hi>the parent</Hi>: {parentOne} − {parentOf} − 1 = {parent}.
      </>
    ),
    alt: `select1(${parentOf}) is bit ${parentOne}; ${parentOne - parentOf} zeros come before it, so the parent of node ${parentOf} is node ${parent}.`,
    focus: bits.at(parentOne),
  },
  {
    caption: (
      <>
        A second bit vector marks the nodes where a <Hi>key ends</Hi>. A key's ID is the number of marked nodes before it
        (rank₁), so IDs take no space: node {mergeNode} is key {rank1(terminal, mergeNode)}.
      </>
    ),
    alt: `Terminal bits ${terminal}: nodes ${nodes.filter((n) => n.terminal).map((n) => n.id).join(", ")} end a key. Node ${mergeNode} has ${rank1(terminal, mergeNode)} marked nodes before it, so it is key ${rank1(terminal, mergeNode)}, ${keys[rank1(terminal, mergeNode)]}.`,
    focus: W / 2,
  },
  {
    caption: (
      <>
        Lookup <code>{merge.key}</code>: at each node select₀ finds the children, the first byte picks one, and the whole
        edge must match. It ends on a marked node: <Hi>key {merge.keyId}</Hi>.
      </>
    ),
    alt: `Lookup ${merge.key}: ${merge.steps.map((s) => `node ${s.from} to node ${s.to} on "${s.consumed}"`).join(", ")}; ${verdict(merge)}.`,
    focus: x[mergeNode],
  },
  {
    caption: (
      <>
        Lookup <code>{miss.key}</code>: {verdict(miss).replace(/: not found$/, "")}, so the key is{" "}
        <Hi tone="red">not in the set</Hi>.
      </>
    ),
    alt: `Lookup ${miss.key}: ${verdict(miss)}.`,
    focus: x[miss.steps.at(-1)!.to >= 0 ? miss.steps.at(-1)!.to : miss.steps.at(-1)!.from],
  },
];

export function LoudsFigure() {
  return (
    <Frames id="louds" title="A tree as a string of bits" width={W} frames={frames}>
      {(f) => <Stage f={f} />}
    </Frames>
  );
}

function Stage({ f }: { f: number }) {
  const walk = f === 7 ? merge : f === 8 ? miss : null;
  const last = walk?.steps.at(-1);
  // Nodes the lookup reached; on a refusal the last candidate is drawn apart.
  const refused = walk && walk.stop !== "found" && walk.stop !== "not-terminal" ? last!.to : -1;
  const reached = new Set<number>(walk ? [0, ...walk.steps.map((s) => s.to).filter((t) => t >= 0 && t !== refused)] : []);

  const nodeTone = (v: number) => {
    if (f === 4) return v === kidsStep.from ? "focus" : v >= kidsStep.first && v <= kidsEnd ? "teal" : "";
    if (f === 5) return v === parentOf ? "focus" : v === parent ? "teal" : "";
    if (f === 6) return v === mergeNode ? "focus" : nodes[v].terminal ? "teal" : "";
    if (v === refused) return "red";
    if (walk && reached.has(v)) return v === last!.to && walk.stop === "found" ? "teal" : "focus";
    return "";
  };
  const bitTone = (i: number) => {
    if (f === 4) {
      if (i === kidsStep.select0) return "focus";
      if (i > kidsStep.select0 && i <= kidsStep.select0 + kidsStep.count) return "teal";
    }
    if (f === 5) {
      if (i === parentOne) return "focus";
      if (i < parentOne && louds[i] === "0") return "teal";
    }
    return "";
  };
  const ring = (v: number) => nodes[v].terminal && (f === 6 || (f === 7 && v === mergeNode));

  return (
    <svg viewBox={`0 0 ${W} 560`} aria-hidden="true">
      {/* frame 1: the keys */}
      <g className={f === 0 ? "show" : "hide"}>
        {byteOrder.map((k, i) => (
          <text key={k} x={W / 2} y={150 + i * 52} className="mono big" textAnchor="middle">
            {k}
          </text>
        ))}
      </g>

      {/* the tree */}
      <g className={f >= 1 ? "show" : "hide"}>
        {nodes.slice(1).map((n) => {
          const tone = n.id === refused ? "red" : reached.has(n.id) && reached.has(n.parent) ? "focus" : "";
          const l = labelAt(n.id);
          const w = n.edge.length * 16 * 0.6 + 16;
          const lit = (f === 1 && n.id === scopeEdge) || (walk && reached.has(n.id) && n.id !== 0);
          return (
            <g key={n.id}>
              <line x1={x[n.parent]} y1={y(n.parent)} x2={x[n.id]} y2={y(n.id)} className={`edge ${tone}`} />
              <rect x={l.x - w / 2} y={l.y - 14} width={w} height={26} rx={5} className={`label-bg ${n.id === refused ? "red" : lit ? (f === 1 ? "teal" : "focus") : ""}`} />
              <text x={l.x} y={l.y + 5} textAnchor="middle" className="mono edge-text">
                {n.edge}
              </text>
            </g>
          );
        })}
        {nodes.map((n) => (
          <g key={n.id} className={`node ${nodeTone(n.id)}`}>
            <circle cx={x[n.id]} cy={y(n.id)} r={18} className={n.id === refused ? "candidate" : ""} />
            {ring(n.id) && <circle cx={x[n.id]} cy={y(n.id)} r={24} className="ring" />}
            <text x={x[n.id]} y={y(n.id) + 6} textAnchor="middle" className={`mono id ${f >= 2 ? "show" : "hide"} ${f === 2 ? "teal-text" : ""}`}>
              {n.id}
            </text>
            {ring(n.id) && (
              <text x={x[n.id] + 32} y={y(n.id) + 6} className="mono small teal-text">
                key {n.keyId}
              </text>
            )}
          </g>
        ))}
      </g>

      {/* frames 4-6: the LOUDS bits */}
      <g className={f >= 3 && f <= 5 ? "show" : "hide"}>
        <text x={bits.x0 - 16} y={BITS_Y + 6} textAnchor="end" className={`small ${f === 3 ? "teal-text" : "dim"}`}>
          LOUDS
        </text>
        {[...louds].map((b, i) => (
          <Bit key={i} x={bits.at(i)} b={b} tone={bitTone(i)} under={String(i)} />
        ))}
        <Brace from={0} to={1} label="root" />
        {nodes.map((n) => {
          const [s, e] = group(n.id);
          return <Brace key={n.id} from={s} to={e} label={`${n.id}`} />;
        })}
        {f === 4 && <Cursor x={bits.at(kidsStep.select0)} label={`select₀(${kidsStep.from}) = ${kidsStep.select0}`} />}
        {f === 5 && <Cursor x={bits.at(parentOne)} label={`select₁(${parentOf}) = ${parentOne}`} />}
      </g>

      {/* frame 7: the terminal bits */}
      <g className={f === 6 ? "show" : "hide"}>
        <text x={term.x0 - 16} y={BITS_Y + 6} textAnchor="end" className="dim small">
          terminal
        </text>
        {[...terminal].map((b, v) => (
          <Bit key={v} x={term.at(v)} b={b} tone={v === mergeNode ? "focus" : b === "1" && v < mergeNode ? "teal" : ""} under={String(v)} />
        ))}
        <text x={W / 2} y={BITS_Y + 90} textAnchor="middle" className="mono small">
          rank₁({mergeNode}) = {rank1(terminal, mergeNode)} marked before node {mergeNode} → key {rank1(terminal, mergeNode)} = "
          {keys[rank1(terminal, mergeNode)]}"
        </text>
      </g>

      {/* frames 8-9: the lookup */}
      {walk && <Query walk={walk} />}
    </svg>
  );
}

function Bit({ x: cx, b, tone, under }: { x: number; b: string; tone: string; under: string }) {
  return (
    <g className={`bit ${tone}`}>
      <rect x={cx - CELL / 2 + 3} y={BITS_Y - 22} width={CELL - 6} height={40} rx={4} />
      <text x={cx} y={BITS_Y + 7} textAnchor="middle" className={`mono ${b === "1" ? "one" : "zero"}`}>
        {b}
      </text>
      <text x={cx} y={BITS_Y + 40} textAnchor="middle" className="mono tiny dim">
        {under}
      </text>
    </g>
  );
}

function Brace({ from, to, label }: { from: number; to: number; label: string }) {
  const x1 = bits.x0 + from * CELL + 6;
  const x2 = bits.x0 + (to + 1) * CELL - 6;
  const yb = BITS_Y - 36;
  return (
    <g className="brace">
      <path d={`M${x1} ${yb + 6} V${yb} H${x2} V${yb + 6}`} />
      <text x={(x1 + x2) / 2} y={yb - 6} textAnchor="middle" className="mono tiny dim">
        {label}
      </text>
    </g>
  );
}

function Cursor({ x: cx, label }: { x: number; label: string }) {
  return (
    <g className="cursor">
      <path d={`M${cx} ${BITS_Y + 54} l-8 12 h16 z`} />
      <text x={cx} y={BITS_Y + 88} textAnchor="middle" className="mono small">
        {label}
      </text>
    </g>
  );
}

/** The query, one box per step, each holding its own text so no font metric is assumed. */
function Query({ walk }: { walk: Lookup }) {
  const pad = 10;
  const charW = 15; // box width per byte; the text centres inside, whatever the font
  const segs = walk.steps.map((s, i) => {
    const isLast = i === walk.steps.length - 1;
    const bad = isLast && walk.stop !== "found" && walk.stop !== "not-terminal";
    const edge = s.to >= 0 ? nodes[s.to].edge : "";
    const ghost = bad && walk.stop === "short" ? edge.slice(s.consumed.length) : "";
    return { s, bad, ghost };
  });
  const widths = segs.map(({ s, ghost }) => (s.consumed.length + ghost.length) * charW + pad * 2);
  const total = widths.reduce((a, b) => a + b + 8, -8);
  let left = W / 2 - total / 2;
  return (
    <g>
      <text x={left - 16} y={BITS_Y + 6} textAnchor="end" className="dim small">
        query
      </text>
      {segs.map(({ s, bad, ghost }, i) => {
        const bx = left;
        left += widths[i] + 8;
        const used = s.consumed.length * charW + pad * 2;
        return (
          <g key={i}>
            <rect x={bx} y={BITS_Y - 20} width={used} height={34} rx={4} className={bad ? "seg red" : "seg focus"} />
            <text x={bx + used / 2} y={BITS_Y + 4} textAnchor="middle" className="mono query">
              {s.consumed}
            </text>
            {ghost && (
              <>
                <rect x={bx + used} y={BITS_Y - 20} width={ghost.length * charW + 4} height={34} rx={4} className="seg ghost" />
                <text x={bx + used + (ghost.length * charW + 4) / 2} y={BITS_Y + 4} textAnchor="middle" className="mono query red-text">
                  {ghost}
                </text>
              </>
            )}
            <text x={bx + used / 2} y={BITS_Y + 40} textAnchor="middle" className="mono tiny dim">
              {s.from} → {s.to >= 0 ? s.to : "none"}
            </text>
          </g>
        );
      })}
      <text x={W / 2} y={BITS_Y + 90} textAnchor="middle" className={`mono small ${walk.stop === "found" ? "teal-text" : "red-text"}`}>
        {verdict(walk)}
      </text>
    </g>
  );
}
