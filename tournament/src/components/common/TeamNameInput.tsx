import { useEffect, useRef } from 'react';
import type { ComponentPropsWithoutRef } from 'react';
import { insertTournamentTeamName, limitTournamentTeamName } from '../../utils/registration';

type TeamNameInputProps = Omit<ComponentPropsWithoutRef<'input'>, 'value' | 'onChange' | 'maxLength' | 'type' | 'onPaste'> & {
  value: string;
  onValueChange: (value: string) => void;
};

export function TeamNameInput({ value, onValueChange, ...props }: TeamNameInputProps) {
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const input = inputRef.current;
    if (!input) return;
    // The native maxlength attribute counts UTF-16 units. Use the same
    // Unicode character count as the server, including supplementary characters.
    const preventOverflow = (event: InputEvent) => {
      if (!event.inputType?.startsWith('insert') || event.isComposing || !event.data) return;
      const start = input.selectionStart ?? input.value.length;
      const end = input.selectionEnd ?? start;
      if (insertTournamentTeamName(input.value, start, end, event.data).truncated) {
        event.preventDefault();
      }
    };
    input.addEventListener('beforeinput', preventOverflow);
    return () => input.removeEventListener('beforeinput', preventOverflow);
  }, []);

  return (
    <input
      {...props}
      ref={inputRef}
      type="text"
      value={limitTournamentTeamName(value)}
      onChange={(event) => onValueChange(limitTournamentTeamName(event.currentTarget.value))}
      onPaste={(event) => {
        const text = event.clipboardData.getData('text');
        if (!text) return;
        const input = event.currentTarget;
        const start = input.selectionStart ?? input.value.length;
        const end = input.selectionEnd ?? start;
        const next = insertTournamentTeamName(input.value, start, end, text);
        event.preventDefault();
        input.value = next.value;
        input.setSelectionRange(next.cursor, next.cursor);
        onValueChange(next.value);
      }}
    />
  );
}
