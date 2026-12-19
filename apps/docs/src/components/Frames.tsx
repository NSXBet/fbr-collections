import { useEffect, useRef, useState, type ReactNode } from "react";

export type Frame = {
  caption: ReactNode;
  /** What the frame shows, in words, for screen readers. */
  alt: string;
  /** The x of the frame's subject in the figure's 0..width units: narrow screens scroll it into view. */
  focus: number;
};

const frameFromHash = (id: string, count: number) => {
  const m = location.hash.match(new RegExp(`^#${id}-(\\d+)$`));
  return m ? Math.min(count - 1, Math.max(0, Number(m[1]) - 1)) : null;
};

/**
 * A figure in frames: one idea per frame, stepped with the buttons, the
 * dots, or the arrow keys while the figure has focus. The figure draws
 * itself from the frame index, and #id-N links to frame N.
 */
export function Frames({
  id,
  title,
  width,
  frames,
  children,
}: {
  id: string;
  title: string;
  width: number;
  frames: Frame[];
  children: (frame: number) => ReactNode;
}) {
  const [i, setI] = useState(() => frameFromHash(id, frames.length) ?? 0);
  const stage = useRef<HTMLDivElement>(null);
  const go = (n: number) => setI(Math.min(frames.length - 1, Math.max(0, n)));

  useEffect(() => {
    const onHash = () => {
      const n = frameFromHash(id, frames.length);
      if (n !== null) setI(n);
    };
    addEventListener("hashchange", onHash);
    return () => removeEventListener("hashchange", onHash);
  }, [id, frames.length]);

  useEffect(() => {
    if (location.hash.startsWith(`#${id}-`) || i > 0) history.replaceState(null, "", `#${id}-${i + 1}`);
    // On a narrow screen the figure scrolls sideways: bring this frame's subject into view.
    const el = stage.current;
    if (el && el.scrollWidth > el.clientWidth) {
      const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
      const x = (frames[i].focus / width) * el.scrollWidth - el.clientWidth / 2;
      el.scrollTo({ left: x, behavior: reduce ? "auto" : "smooth" });
    }
  }, [id, i, frames, width]);

  const first = i === 0;
  const last = i === frames.length - 1;
  return (
    <figure
      className="frames"
      id={id}
      tabIndex={0}
      aria-label={title}
      aria-roledescription="stepped figure"
      onKeyDown={(e) => {
        if (e.altKey || e.metaKey || e.ctrlKey || e.shiftKey) return; // leave browser shortcuts alone
        if (e.key === "ArrowRight") (go(i + 1), e.preventDefault());
        if (e.key === "ArrowLeft") (go(i - 1), e.preventDefault());
      }}
    >
      <div className="frames-head">
        <span className="frames-title">{title}</span>
        <span className="frames-count">
          {i + 1} / {frames.length}
        </span>
      </div>
      <div className="frames-stage" ref={stage} role="img" aria-label={frames[i].alt}>
        {children(i)}
      </div>
      <figcaption>
        <div className="frames-caption" aria-live="polite">
          <span className="sr-only">
            Frame {i + 1} of {frames.length}.{" "}
          </span>
          {frames[i].caption}
        </div>
        <div className="frames-nav">
          {/* aria-disabled, not disabled: a disabled button drops keyboard focus. */}
          <button type="button" onClick={() => go(i - 1)} aria-disabled={first} aria-label="Previous frame">
            ←
          </button>
          <div className="dots">
            {frames.map((_, n) => (
              <button
                type="button"
                key={n}
                className={n === i ? "dot on" : "dot"}
                onClick={() => go(n)}
                aria-label={`Frame ${n + 1}`}
                aria-current={n === i ? "step" : undefined}
              />
            ))}
          </div>
          <button type="button" onClick={() => go(i + 1)} aria-disabled={last} aria-label="Next frame">
            →
          </button>
        </div>
      </figcaption>
    </figure>
  );
}

/** A term in a caption, in the same colour as what it names in the figure. */
export function Hi({ children, tone = "teal" }: { children: ReactNode; tone?: "teal" | "red" | "focus" }) {
  return <strong className={`hi ${tone}`}>{children}</strong>;
}
