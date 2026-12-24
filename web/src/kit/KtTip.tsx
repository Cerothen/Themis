import { Tooltip, type TooltipProps } from '@mantine/core';
import { cloneElement, useEffect, useRef, useState, type CSSProperties, type HTMLAttributes, type PointerEvent, type ReactElement } from 'react';
import { PRESS_MS, STAY_MS } from '../lib/press';

interface Props extends Pick<TooltipProps, 'label' | 'maw' | 'withArrow'> {
  children: ReactElement<HTMLAttributes<HTMLElement>>;
}

const pressable: CSSProperties = { userSelect: 'none', WebkitUserSelect: 'none', WebkitTouchCallout: 'none' };

/**
 * An explanation in a bubble: under the mouse, at the keyboard's focus, and by a finger. There it
 * stays after letting go, until something else is touched or its time is up. A tap opens it where a
 * tap does nothing else; a long press always.
 */
export function KtTip({ children, ...rest }: Props) {
  const [held, setHeld] = useState(false);
  const down = useRef(0);
  useEffect(() => {
    if (!held) return;
    const close = () => setHeld(false);
    const timer = setTimeout(close, STAY_MS);
    document.addEventListener('pointerdown', close, true);
    return () => { clearTimeout(timer); document.removeEventListener('pointerdown', close, true); };
  }, [held]);
  const child = cloneElement(children, {
    style: { ...pressable, ...children.props.style },
    onPointerDown: (e: PointerEvent) => { down.current = e.pointerType === 'touch' ? e.timeStamp : 0; },
    onPointerUp: (e: PointerEvent<HTMLElement>) => {
      if (!down.current) return;
      const long = e.timeStamp - down.current >= PRESS_MS;
      if (long || getComputedStyle(e.currentTarget).cursor !== 'pointer') setHeld(true);
    },
    onContextMenu: (e) => { if (down.current) e.preventDefault(); },
  });
  return <Tooltip multiline maw={320} {...rest} opened={held || undefined} events={{ hover: true, focus: true, touch: true }}>{child}</Tooltip>;
}
