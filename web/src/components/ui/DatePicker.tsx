import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
} from "react";
import { createPortal } from "react-dom";
import {
  addDays,
  addMonths,
  calendarDate,
  calendarDays,
  clampDate,
  isDateAvailable,
} from "./calendar";
import { resolveDropdownStyle } from "./selectPosition";
import styles from "./DatePicker.module.scss";

interface DatePickerProps {
  value: string;
  onChange: (value: string) => void;
  today: string;
  label: string;
  min?: string;
  max?: string;
}

function CalendarIcon() {
  return (
    <svg
      width="15"
      height="15"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      aria-hidden="true"
    >
      <rect x="3" y="5" width="18" height="16" rx="2" />
      <path d="M16 3v4M8 3v4M3 11h18" />
    </svg>
  );
}

export function DatePicker({
  value,
  onChange,
  today,
  label,
  min,
  max,
}: DatePickerProps) {
  const id = useId();
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const focusDay = useRef(false);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(value);
  const [month, setMonth] = useState(value.slice(0, 7));
  const [position, setPosition] = useState<CSSProperties | null>(null);
  const days = calendarDays(month);
  const lowerBound = min || "1900-01-01";
  const upperBound = max || "9999-12-31";
  const available = (date: string) =>
    isDateAvailable(date, lowerBound, upperBound);

  const close = useCallback((restoreFocus = true) => {
    setOpen(false);
    if (restoreFocus) trigger.current?.focus({ preventScroll: true });
  }, []);

  function show() {
    if (open) {
      close();
      return;
    }
    const next = clampDate(value || today, lowerBound, upperBound);
    setActive(next);
    setMonth(next.slice(0, 7));
    setPosition(null);
    focusDay.current = true;
    setOpen(true);
  }

  function select(date: string) {
    if (!available(date)) return;
    if (date !== value) onChange(date);
    close();
  }

  function moveTo(date: string, focus = true) {
    const next = clampDate(date, lowerBound, upperBound);
    focusDay.current = focus;
    setActive(next);
    setMonth(next.slice(0, 7));
  }

  useLayoutEffect(() => {
    if (!open) return;
    const update = () => {
      if (!trigger.current) return;
      setPosition(
        resolveDropdownStyle(
          trigger.current.getBoundingClientRect(),
          window.innerWidth,
          window.innerHeight,
          280,
          352,
        ),
      );
    };
    update();
    window.addEventListener("resize", update);
    window.addEventListener("scroll", update, true);
    const observer = new ResizeObserver(update);
    if (trigger.current) observer.observe(trigger.current);
    return () => {
      window.removeEventListener("resize", update);
      window.removeEventListener("scroll", update, true);
      observer.disconnect();
    };
  }, [open]);

  useLayoutEffect(() => {
    if (open && position && focusDay.current) {
      panel.current
        ?.querySelector<HTMLButtonElement>(`[data-date="${active}"]`)
        ?.focus({ preventScroll: true });
      focusDay.current = false;
    }
    // Position changes must not steal focus from the navigation buttons.
  }, [open, active, !!position]);

  useEffect(() => {
    if (!open) return;
    const outside = (event: PointerEvent) => {
      if (
        event.target instanceof Node &&
        !panel.current?.contains(event.target) &&
        !trigger.current?.contains(event.target)
      )
        close(false);
    };
    const focusOutside = (event: FocusEvent) => {
      if (
        event.target instanceof Node &&
        !panel.current?.contains(event.target) &&
        !trigger.current?.contains(event.target)
      )
        close(false);
    };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("focusin", focusOutside);
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("focusin", focusOutside);
    };
  }, [open, close]);

  function handleKeys(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      close();
      return;
    }
    if (event.key === "Tab") {
      // Keep keyboard focus in the date dialog until a selection or Escape.
      const buttons = Array.from(
        panel.current?.querySelectorAll<HTMLButtonElement>(
          'button:not(:disabled):not([tabindex="-1"])',
        ) || [],
      );
      const first = buttons[0],
        last = buttons.at(-1);
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last?.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first?.focus();
      }
      return;
    }
    if (!(event.target instanceof HTMLElement) || !event.target.dataset.date)
      return;
    const weekday = calendarDate(active).getUTCDay();
    const next = {
      ArrowLeft: () => addDays(active, -1),
      ArrowRight: () => addDays(active, 1),
      ArrowUp: () => addDays(active, -7),
      ArrowDown: () => addDays(active, 7),
      Home: () => addDays(active, -weekday),
      End: () => addDays(active, 6 - weekday),
      PageUp: () => addMonths(active, event.shiftKey ? -12 : -1),
      PageDown: () => addMonths(active, event.shiftKey ? 12 : 1),
    }[event.key];
    if (next) {
      event.preventDefault();
      moveTo(next());
    }
  }

  const previous = addMonths(`${month}-01`, -1);
  const nextMonth = addMonths(`${month}-01`, 1);
  return (
    <>
      <button
        ref={trigger}
        type="button"
        className={styles.trigger}
        aria-label={`${label}日期：${value.replaceAll("-", "/")}`}
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={show}
        onKeyDown={(event) => {
          if (event.key === "ArrowDown") {
            event.preventDefault();
            if (!open) show();
          }
        }}
      >
        <span>{value.replaceAll("-", "/")}</span>
        <CalendarIcon />
      </button>
      {open &&
        position &&
        createPortal(
          <div
            ref={panel}
            id={id}
            className={styles.panel}
            style={position}
            role="dialog"
            aria-modal="true"
            aria-labelledby={`${id}-title`}
            onKeyDown={handleKeys}
          >
            <div className={styles.header}>
              <span id={`${id}-title`} className={styles.title}>
                {label}日期
              </span>
              <button
                type="button"
                className={styles.close}
                aria-label="关闭日历"
                onClick={() => close()}
              >
                ×
              </button>
            </div>
            <div className={styles.navigation}>
              <button
                type="button"
                className={styles.nav}
                aria-label="上个月"
                disabled={previous.slice(0, 7) < lowerBound.slice(0, 7)}
                onClick={() => moveTo(addMonths(active, -1), false)}
              >
                ‹
              </button>
              <span className={styles.month} aria-live="polite">
                {Number(month.slice(0, 4))} 年 {Number(month.slice(5, 7))} 月
              </span>
              <button
                type="button"
                className={styles.nav}
                aria-label="下个月"
                disabled={nextMonth.slice(0, 7) > upperBound.slice(0, 7)}
                onClick={() => moveTo(addMonths(active, 1), false)}
              >
                ›
              </button>
            </div>
            <table
              className={styles.calendar}
              role="grid"
              aria-label={`${month} 日期`}
            >
              <thead>
                <tr>
                  {["日", "一", "二", "三", "四", "五", "六"].map((day) => (
                    <th key={day} scope="col">
                      {day}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {Array.from({ length: 6 }, (_, week) => (
                  <tr key={week}>
                    {days.slice(week * 7, week * 7 + 7).map((date) => (
                      <td key={date} aria-selected={date === value}>
                        <button
                          type="button"
                          data-date={date}
                          aria-label={date}
                          aria-current={date === today ? "date" : undefined}
                          tabIndex={date === active ? 0 : -1}
                          disabled={!available(date)}
                          className={[
                            styles.day,
                            date.slice(0, 7) !== month ? styles.adjacent : "",
                            date === today ? styles.today : "",
                            date === value ? styles.selected : "",
                          ].join(" ")}
                          onClick={() => select(date)}
                        >
                          {Number(date.slice(8, 10))}
                        </button>
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
            <div className={styles.footer}>
              <span>{value.replaceAll("-", "/")}</span>
              <button
                type="button"
                disabled={!available(today)}
                onClick={() => select(today)}
              >
                今天
              </button>
            </div>
          </div>,
          document.body,
        )}
    </>
  );
}
