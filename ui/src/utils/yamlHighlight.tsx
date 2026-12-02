import React from 'react';
import { escapeRegExp } from './highlight';

export type YamlTokenType =
  | 'plain'
  | 'comment'
  | 'doc'
  | 'punct'
  | 'key'
  | 'string'
  | 'quotedString'
  | 'number'
  | 'boolean'
  | 'null'
  | 'timestamp'
  | 'blockIndicator'
  | 'anchor'
  | 'blockText';

export interface YamlToken {
  type: YamlTokenType;
  text: string;
}

const TOKEN_CLASSES: Record<YamlTokenType, string> = {
  plain: '',
  comment: 'text-gray-500 italic',
  doc: 'text-gray-500 font-semibold',
  punct: 'text-gray-400',
  key: 'text-sky-300',
  string: 'text-emerald-200',
  quotedString: 'text-emerald-300',
  number: 'text-amber-300',
  boolean: 'text-purple-300',
  null: 'text-rose-300 italic',
  timestamp: 'text-cyan-300',
  blockIndicator: 'text-pink-300 font-semibold',
  anchor: 'text-violet-300',
  blockText: 'text-amber-100/90',
};

const BLOCK_SCALAR_RE = /^[|>](?:[+-]\d*|\d*[+-]?)$/;
const BOOLEAN_RE = /^(?:true|false|True|False|TRUE|FALSE)$/;
const NULL_RE = /^(?:null|Null|NULL|~)$/;
const NUMBER_RE = /^[+-]?(?:\d+(?:\.\d+)?(?:[eE][+-]?\d+)?|0x[0-9a-fA-F]+|0o[0-7]+|\.inf|\.nan)$/;
const TIMESTAMP_RE = /^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?)?$/;

export const isYamlPath = (path: string): boolean => /\.ya?ml$/i.test(path.trim());

// Finds the index of a trailing `#` comment outside single/double quotes.
function findInlineCommentIndex(text: string): number {
  let inSingle = false;
  let inDouble = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === '\\' && inDouble) {
      i++;
      continue;
    }
    if (ch === "'" && !inDouble) {
      inSingle = !inSingle;
    } else if (ch === '"' && !inSingle) {
      inDouble = !inDouble;
    } else if (ch === '#' && !inSingle && !inDouble) {
      if (i === 0 || /\s/.test(text[i - 1])) {
        return i;
      }
    }
  }
  return -1;
}

// Finds the `:` separating a mapping key from its value (must be followed by whitespace or EOL).
function findMappingColonIndex(text: string): number {
  if (!text || text[0] === '#' || text[0] === '{' || text[0] === '[') {
    return -1;
  }

  let inSingle = false;
  let inDouble = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === '\\' && inDouble) {
      i++;
      continue;
    }
    if (ch === "'" && !inDouble) {
      inSingle = !inSingle;
    } else if (ch === '"' && !inSingle) {
      inDouble = !inDouble;
    } else if (ch === ':' && !inSingle && !inDouble) {
      const next = text[i + 1];
      if (next === undefined || /\s/.test(next)) {
        return i;
      }
    }
  }
  return -1;
}

function classifyScalar(value: string): { type: YamlTokenType; startsBlock: boolean } {
  if (BLOCK_SCALAR_RE.test(value)) {
    return { type: 'blockIndicator', startsBlock: true };
  }
  if (value === '{}' || value === '[]') {
    return { type: 'punct', startsBlock: false };
  }
  if (
    (value.startsWith('"') && value.endsWith('"') && value.length >= 2) ||
    (value.startsWith("'") && value.endsWith("'") && value.length >= 2)
  ) {
    return { type: 'quotedString', startsBlock: false };
  }
  if (NULL_RE.test(value)) {
    return { type: 'null', startsBlock: false };
  }
  if (BOOLEAN_RE.test(value)) {
    return { type: 'boolean', startsBlock: false };
  }
  if (TIMESTAMP_RE.test(value)) {
    return { type: 'timestamp', startsBlock: false };
  }
  if (NUMBER_RE.test(value)) {
    return { type: 'number', startsBlock: false };
  }
  return { type: 'string', startsBlock: false };
}

function tokenizeValue(raw: string): { tokens: YamlToken[]; startsBlock: boolean } {
  const tokens: YamlToken[] = [];
  if (!raw) return { tokens, startsBlock: false };

  const commentIdx = findInlineCommentIndex(raw);
  const valuePart = commentIdx >= 0 ? raw.slice(0, commentIdx) : raw;
  const commentPart = commentIdx >= 0 ? raw.slice(commentIdx) : '';

  const trimmedEnd = valuePart.trimEnd();
  const trailingSpaces = valuePart.slice(trimmedEnd.length);

  let rest = trimmedEnd;
  let startsBlock = false;

  // Optional YAML anchor (&a), alias (*a), or tag (!!str / !tag)
  const prefixMatch = rest.match(/^([&*!]\S+)(\s*)(.*)$/);
  if (prefixMatch) {
    tokens.push({ type: 'anchor', text: prefixMatch[1] });
    if (prefixMatch[2]) {
      tokens.push({ type: 'plain', text: prefixMatch[2] });
    }
    rest = prefixMatch[3];
  }

  if (rest) {
    const classified = classifyScalar(rest);
    startsBlock = classified.startsBlock;
    tokens.push({ type: classified.type, text: rest });
  }

  if (trailingSpaces) {
    tokens.push({ type: 'plain', text: trailingSpaces });
  }
  if (commentPart) {
    tokens.push({ type: 'comment', text: commentPart });
  }

  return { tokens, startsBlock };
}

export function tokenizeYamlLines(lines: string[]): YamlToken[][] {
  const result: YamlToken[][] = [];
  let blockIndent: number | null = null;

  for (const line of lines) {
    if (blockIndent !== null) {
      if (line.trim() === '') {
        result.push([{ type: 'plain', text: line }]);
        continue;
      }
      const indent = line.length - line.trimStart().length;
      if (indent > blockIndent) {
        result.push([{ type: 'blockText', text: line }]);
        continue;
      }
      blockIndent = null;
    }

    if (line.trim() === '') {
      result.push([{ type: 'plain', text: line }]);
      continue;
    }

    const lineIndent = line.length - line.trimStart().length;
    const leadingSpaces = line.slice(0, lineIndent);
    let rest = line.slice(lineIndent);

    // Full-line comment
    if (rest.startsWith('#')) {
      const tokens: YamlToken[] = [];
      if (leadingSpaces) tokens.push({ type: 'plain', text: leadingSpaces });
      tokens.push({ type: 'comment', text: rest });
      result.push(tokens);
      continue;
    }

    // Document start/end marker (`---` or `...`)
    const docMatch = rest.match(/^(---|\.\.\.)(\s*)(#.*)?$/);
    if (docMatch) {
      const tokens: YamlToken[] = [];
      if (leadingSpaces) tokens.push({ type: 'plain', text: leadingSpaces });
      tokens.push({ type: 'doc', text: docMatch[1] });
      if (docMatch[2]) tokens.push({ type: 'plain', text: docMatch[2] });
      if (docMatch[3]) tokens.push({ type: 'comment', text: docMatch[3] });
      result.push(tokens);
      continue;
    }

    const tokens: YamlToken[] = [];
    if (leadingSpaces) {
      tokens.push({ type: 'plain', text: leadingSpaces });
    }

    // Consume one or more list item prefixes (`- ` or bare `-`)
    while (rest === '-' || /^-\s+/.test(rest)) {
      const listMatch = rest.match(/^(-)(\s*)(.*)$/);
      if (!listMatch) break;
      tokens.push({ type: 'punct', text: listMatch[1] });
      if (listMatch[2]) tokens.push({ type: 'plain', text: listMatch[2] });
      rest = listMatch[3];
    }

    if (!rest) {
      result.push(tokens);
      continue;
    }

    if (rest.startsWith('#')) {
      tokens.push({ type: 'comment', text: rest });
      result.push(tokens);
      continue;
    }

    const colonIdx = findMappingColonIndex(rest);
    if (colonIdx > 0) {
      const keyText = rest.slice(0, colonIdx);
      const afterColon = rest.slice(colonIdx + 1);
      const spaceMatch = afterColon.match(/^(\s*)(.*)$/);
      const spacesAfterColon = spaceMatch ? spaceMatch[1] : '';
      const rawValue = spaceMatch ? spaceMatch[2] : '';

      tokens.push({ type: 'key', text: keyText });
      tokens.push({ type: 'punct', text: ':' });
      if (spacesAfterColon) {
        tokens.push({ type: 'plain', text: spacesAfterColon });
      }
      if (rawValue) {
        const val = tokenizeValue(rawValue);
        tokens.push(...val.tokens);
        if (val.startsBlock) {
          blockIndent = lineIndent;
        }
      }
      result.push(tokens);
      continue;
    }

    // Bare value (e.g., list item scalar or continuation line)
    const val = tokenizeValue(rest);
    tokens.push(...val.tokens);
    if (val.startsBlock) {
      blockIndent = lineIndent;
    }
    result.push(tokens);
  }

  return result;
}

// Renders tokenized YAML for a single line, layering search query highlights even across token boundaries.
export function renderYamlTokens(tokens: YamlToken[], searchQuery = ''): React.ReactNode {
  const trimmed = searchQuery.trim();
  if (!trimmed) {
    return tokens.map((token, idx) =>
      TOKEN_CLASSES[token.type] ? (
        <span key={idx} className={TOKEN_CLASSES[token.type]}>
          {token.text}
        </span>
      ) : (
        <React.Fragment key={idx}>{token.text}</React.Fragment>
      )
    );
  }

  const fullLine = tokens.map((t) => t.text).join('');
  const regex = new RegExp(escapeRegExp(trimmed), 'gi');
  const ranges: Array<[number, number]> = [];
  let match: RegExpExecArray | null;
  while ((match = regex.exec(fullLine)) !== null) {
    if (match[0].length === 0) break;
    ranges.push([match.index, match.index + match[0].length]);
  }

  if (ranges.length === 0) {
    return renderYamlTokens(tokens);
  }

  const nodes: React.ReactNode[] = [];
  let offset = 0;
  let rangeIdx = 0;

  tokens.forEach((token, tokenIdx) => {
    const tokenStart = offset;
    const tokenEnd = offset + token.text.length;
    offset = tokenEnd;

    const cls = TOKEN_CLASSES[token.type];
    let pos = tokenStart;
    const pieces: React.ReactNode[] = [];
    let pieceIdx = 0;

    while (rangeIdx < ranges.length && ranges[rangeIdx][1] <= tokenStart) {
      rangeIdx++;
    }

    let r = rangeIdx;
    while (r < ranges.length && ranges[r][0] < tokenEnd) {
      const [mStart, mEnd] = ranges[r];
      if (mStart > pos) {
        pieces.push(
          <React.Fragment key={pieceIdx++}>
            {token.text.slice(pos - tokenStart, mStart - tokenStart)}
          </React.Fragment>
        );
      }
      const hiStart = Math.max(pos, mStart);
      const hiEnd = Math.min(tokenEnd, mEnd);
      if (hiEnd > hiStart) {
        pieces.push(
          <mark
            key={pieceIdx++}
            className="bg-amber-400/40 text-amber-100 rounded px-0.5 font-semibold"
          >
            {token.text.slice(hiStart - tokenStart, hiEnd - tokenStart)}
          </mark>
        );
      }
      pos = hiEnd;
      if (mEnd <= tokenEnd) {
        r++;
      } else {
        break;
      }
    }

    if (pos < tokenEnd) {
      pieces.push(
        <React.Fragment key={pieceIdx}>{token.text.slice(pos - tokenStart)}</React.Fragment>
      );
    }

    nodes.push(
      cls ? (
        <span key={tokenIdx} className={cls}>
          {pieces}
        </span>
      ) : (
        <React.Fragment key={tokenIdx}>{pieces}</React.Fragment>
      )
    );
  });

  return nodes;
}
