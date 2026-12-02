import React from 'react';
import { diffLines } from 'diff';

interface DiffViewProps {
  oldText: string;
  newText: string;
}

export const DiffView: React.FC<DiffViewProps> = ({ oldText, newText }) => {
  const diff = diffLines(oldText, newText);

  return (
    <div className="font-mono text-xs overflow-x-auto bg-white border rounded">
      {diff.map((part, index) => {
        const color = part.added
          ? 'bg-green-100 text-green-800'
          : part.removed
          ? 'bg-red-100 text-red-800'
          : 'text-gray-600';
        const prefix = part.added ? '+ ' : part.removed ? '- ' : '  ';
        const splitLines = part.value.split('\n');
        return (
          <div key={index} className={`${color} whitespace-pre-wrap`}>
            {splitLines.map((line, i) => {
              if (i === splitLines.length - 1 && line === '') return null;
              return (
                <div key={i} className="px-2">
                  {prefix}
                  {line}
                </div>
              );
            })}
          </div>
        );
      })}
    </div>
  );
};
