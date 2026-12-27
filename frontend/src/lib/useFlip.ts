import { RefObject, useEffect, useLayoutEffect, useRef } from "react";

type Position = { x: number; y: number };

function measure(container: HTMLElement) {
  const elements = new Map<string, { element: HTMLElement; position: Position }>();
  container.querySelectorAll<HTMLElement>("[data-flip]").forEach((element) => {
    elements.set(element.dataset.flip!, {
      element,
      position: { x: element.offsetLeft, y: element.offsetTop },
    });
  });
  return elements;
}

/**
 * Glides elements marked with data-flip to their new place whenever the layout
 * changes. The container must be their nearest positioned ancestor. `skipRef`
 * holds the id of an element that is already being animated, such as a card
 * that was just dropped.
 */
export function useFlip(container: RefObject<HTMLElement | null>, skipRef: RefObject<string | null>) {
  const previous = useRef<Map<string, Position> | null>(null);

  useLayoutEffect(() => {
    if (!container.current) return;
    const current = measure(container.current);
    const before = previous.current;
    previous.current = new Map([...current].map(([id, { position }]) => [id, position]));
    if (!before || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;

    const timing = { duration: 420, easing: "cubic-bezier(0.22, 1, 0.36, 1)" };
    for (const [id, { element, position }] of current) {
      if (id === skipRef.current) continue;
      const from = before.get(id);
      if (!from) {
        element.animate([{ opacity: 0, scale: 0.96 }, { opacity: 1, scale: 1 }], timing);
      } else if (from.x !== position.x || from.y !== position.y) {
        const offset = `${from.x - position.x}px ${from.y - position.y}px`;
        element.animate([{ translate: offset }, { translate: "0 0" }], timing);
      }
    }
    if (skipRef.current && before.get(skipRef.current)) {
      const from = before.get(skipRef.current)!;
      const to = previous.current.get(skipRef.current);
      if (!to || from.x !== to.x || from.y !== to.y) skipRef.current = null;
    }
  });

  // Resizing the window moves cards too, but that should not be animated.
  useEffect(() => {
    const element = container.current;
    if (!element) return;
    const observer = new ResizeObserver(() => {
      previous.current = new Map([...measure(element)].map(([id, { position }]) => [id, position]));
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, [container]);
}
