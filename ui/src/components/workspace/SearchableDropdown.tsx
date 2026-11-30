import React, { useState, useRef } from 'react';
import { ChevronDown, Loader2, X } from 'lucide-react';

interface SearchableDropdownProps {
  label: string;
  value: string;
  onChange: (value: string) => void;
  onSelect?: (value: string) => void;
  options: string[];
  loading?: boolean;
  disabled?: boolean;
  placeholder?: string;
  emptyMessage?: string;
  inputRef?: React.RefObject<HTMLInputElement | null>;
}

export const SearchableDropdown: React.FC<SearchableDropdownProps> = ({
  label,
  value,
  onChange,
  onSelect,
  options,
  loading = false,
  disabled = false,
  placeholder = 'Select or type to search...',
  emptyMessage = 'No matching items found',
  inputRef,
}) => {
  const [isOpen, setIsOpen] = useState(false);
  const [isFiltering, setIsFiltering] = useState(false);
  const internalRef = useRef<HTMLInputElement | null>(null);
  const resolvedRef = inputRef || internalRef;

  const displayedOptions = isFiltering
    ? options.filter((opt) => opt.toLowerCase().includes(value.toLowerCase()))
    : options;

  const handleSelect = (option: string) => {
    onChange(option);
    onSelect?.(option);
    setIsFiltering(false);
    setIsOpen(false);
  };

  return (
    <div className="relative">
      <label className="block text-xs font-medium text-gray-700 mb-1">
        {label}
        {!loading && options.length > 0 && (
          <span className="ml-1 text-gray-400 font-normal">({options.length})</span>
        )}
      </label>
      <div className="relative">
        <input
          ref={resolvedRef}
          type="text"
          value={value}
          disabled={disabled}
          onChange={(e) => {
            onChange(e.target.value);
            setIsFiltering(true);
            setIsOpen(true);
          }}
          onFocus={() => {
            setIsFiltering(false);
            setIsOpen(true);
          }}
          onBlur={() => {
            setTimeout(() => {
              setIsOpen(false);
              setIsFiltering(false);
            }, 180);
          }}
          placeholder={loading ? 'Loading...' : placeholder}
          className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border pl-3 pr-14 py-2 disabled:bg-gray-50 disabled:text-gray-400"
          autoComplete="off"
        />
        <div className="absolute inset-y-0 right-0 flex items-center pr-2 gap-1">
          {loading ? (
            <Loader2 className="h-4 w-4 animate-spin text-gray-400" />
          ) : (
            <>
              {value && !disabled && (
                <button
                  type="button"
                  tabIndex={-1}
                  onMouseDown={(e) => {
                    e.preventDefault();
                    onChange('');
                    setIsFiltering(false);
                    setIsOpen(true);
                    resolvedRef.current?.focus();
                  }}
                  className="p-0.5 text-gray-400 hover:text-gray-600"
                  title="Clear"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
              <button
                type="button"
                tabIndex={-1}
                disabled={disabled}
                onMouseDown={(e) => {
                  e.preventDefault();
                  if (isOpen) {
                    setIsOpen(false);
                    resolvedRef.current?.blur();
                  } else {
                    setIsFiltering(false);
                    setIsOpen(true);
                    resolvedRef.current?.focus();
                  }
                }}
                className="p-0.5 text-gray-400 hover:text-gray-600 disabled:opacity-40"
                title="Toggle options"
              >
                <ChevronDown className={`h-4 w-4 transition-transform ${isOpen ? 'rotate-180' : ''}`} />
              </button>
            </>
          )}
        </div>
      </div>

      {isOpen && !disabled && (
        <ul className="absolute z-30 mt-1 w-full bg-white shadow-lg max-h-60 rounded-md py-1 text-sm ring-1 ring-black ring-opacity-5 overflow-auto focus:outline-none">
          {loading ? (
            <li className="py-2 px-3 text-gray-500 flex items-center gap-2 select-none">
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
              Loading...
            </li>
          ) : displayedOptions.length === 0 ? (
            <li className="py-2 px-3 text-gray-400 select-none">{emptyMessage}</li>
          ) : (
            displayedOptions.map((opt) => (
              <li
                key={opt}
                onMouseDown={(e) => {
                  e.preventDefault();
                  handleSelect(opt);
                }}
                className={`cursor-pointer select-none py-2 px-3 truncate ${
                  opt === value
                    ? 'bg-indigo-50 text-indigo-700 font-medium'
                    : 'text-gray-900 hover:bg-indigo-600 hover:text-white'
                }`}
              >
                {opt}
              </li>
            ))
          )}
        </ul>
      )}
    </div>
  );
};
