import { PasswordInput, TagsInput, Textarea, TextInput, type PasswordInputProps, type TagsInputProps, type TextareaProps, type TextInputProps } from '@mantine/core';
import { useState } from 'react';
import { problemText } from '../lib/problems';
import type { Rule } from '../lib/validate';

/**
 * Inputs that check what is typed. The error appears once the person has left the field, so nobody
 * is told off half way through a word; it goes as soon as the text is right.
 */
function useCheck(rule: Rule, value: string) {
  const [left, setLeft] = useState(!!value);
  const code = left ? rule(value) : '';
  return { error: code ? problemText(code) : undefined, onBlur: () => setLeft(true) };
}

type Own = { rule: Rule; value: string };

export function KtTextInput({ rule, error, ...p }: Omit<TextInputProps, 'value'> & Own) {
  const c = useCheck(rule, p.value);
  return <TextInput {...p} error={error ?? c.error} onBlur={(e) => { c.onBlur(); p.onBlur?.(e); }} />;
}
export function KtPasswordInput({ rule, error, ...p }: Omit<PasswordInputProps, 'value'> & Own) {
  const c = useCheck(rule, p.value);
  return <PasswordInput {...p} error={error ?? c.error} onBlur={(e) => { c.onBlur(); p.onBlur?.(e); }} />;
}
export function KtTextarea({ rule, error, ...p }: Omit<TextareaProps, 'value'> & Own) {
  const c = useCheck(rule, p.value);
  return <Textarea {...p} error={error ?? c.error} onBlur={(e) => { c.onBlur(); p.onBlur?.(e); }} />;
}

/** A list of short texts, each checked by itself. */
export function KtTagsInput({ rule, error, ...p }: Omit<TagsInputProps, 'value'> & { rule: Rule; value: string[] }) {
  const wrong = p.value.filter((v) => rule(v));
  return <TagsInput {...p} acceptValueOnBlur error={error ?? (wrong.length ? `${wrong.join(', ')}: ${problemText(rule(wrong[0]))}` : undefined)} />;
}
