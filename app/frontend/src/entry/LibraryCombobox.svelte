<script lang="ts">
  import { ChevronDown } from '@lucide/svelte';
  import { tick } from 'svelte';
  import {
    filterLibraryOptions,
    formatLibraryOptionTooltip,
    resolveLibraryOption,
    type LibraryOption,
  } from './libraryComboboxHelpers';

  let {
    id,
    value = '',
    options = [],
    disabled = false,
    readonly = false,
    placeholder = '',
    ariaLabel,
    ariaInvalid = false,
    dataColumn,
    dataHelpField,
    className = 'classic-input classic-mono',
    compact = false,
    showUnmatchedHint = false,
    maxVisible = 80,
    onValueChange,
    onOpen,
  }: {
    id?: string;
    value?: string;
    options?: readonly LibraryOption[];
    disabled?: boolean;
    readonly?: boolean;
    placeholder?: string;
    ariaLabel?: string;
    ariaInvalid?: boolean;
    dataColumn?: string;
    dataHelpField?: string;
    className?: string;
    compact?: boolean;
    showUnmatchedHint?: boolean;
    maxVisible?: number;
    onValueChange: (next: string) => void;
    onOpen?: () => void;
  } = $props();

  const fallbackUid = `lib-combo-${Math.random().toString(36).slice(2, 9)}`;
  const listboxId = $derived(`${id ?? fallbackUid}-listbox`);

  let open = $state(false);
  let filtering = $state(false);
  let activeIndex = $state(-1);
  let inputEl = $state<HTMLInputElement | undefined>(undefined);
  let listEl = $state<HTMLUListElement | undefined>(undefined);
  let menuStyle = $state('');

  const resolved = $derived(resolveLibraryOption(options, value));
  const isUnmatched = $derived(showUnmatchedHint && options.length > 0 && value.trim().length > 0 && resolved === null);
  const filtered = $derived(open ? filterLibraryOptions(options, filtering ? value : '', maxVisible) : []);
  const tooltip = $derived(formatLibraryOptionTooltip(resolved, value));

  function computePopupPosition() {
    if (!inputEl || typeof window === 'undefined') return;
    const rect = inputEl.getBoundingClientRect();
    const vw = window.innerWidth || 1280;
    const vh = window.innerHeight || 720;
    const desiredWidth = Math.max(rect.width, compact ? 230 : 260);
    const width = Math.min(desiredWidth, vw - 16);
    const left = Math.max(8, Math.min(rect.left, vw - width - 8));
    const spaceBelow = vh - rect.bottom - 10;
    const spaceAbove = rect.top - 10;
    const openUp = spaceBelow < 180 && spaceAbove > spaceBelow;
    const maxHeight = Math.max(120, Math.min(260, openUp ? spaceAbove : spaceBelow));
    if (openUp) {
      menuStyle = `position:fixed;left:${Math.round(left)}px;bottom:${Math.round(vh - rect.top + 2)}px;width:${Math.round(width)}px;max-height:${Math.round(maxHeight)}px;`;
    } else {
      menuStyle = `position:fixed;left:${Math.round(left)}px;top:${Math.round(rect.bottom + 2)}px;width:${Math.round(width)}px;max-height:${Math.round(maxHeight)}px;`;
    }
  }

  function openMenu(enableFilter: boolean) {
    if (disabled || readonly) return;
    onOpen?.();
    filtering = enableFilter;
    open = true;
    activeIndex = -1;
    computePopupPosition();
  }

  function closeMenu() {
    open = false;
    filtering = false;
    activeIndex = -1;
  }

  function pickOption(opt: LibraryOption) {
    onValueChange(opt.code);
    closeMenu();
    inputEl?.focus();
  }

  function scrollActiveIntoView() {
    void tick().then(() => {
      if (!listEl || activeIndex < 0) return;
      const item = listEl.querySelector<HTMLElement>(`[data-option-index="${activeIndex}"]`);
      item?.scrollIntoView({ block: 'nearest' });
    });
  }

  function handleKeydown(event: KeyboardEvent) {
    if (disabled || readonly) return;
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      if (!open) {
        openMenu(false);
        activeIndex = filtered.length > 0 ? 0 : -1;
      } else if (filtered.length > 0) {
        activeIndex = activeIndex < filtered.length - 1 ? activeIndex + 1 : 0;
      }
      scrollActiveIntoView();
      return;
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      if (!open) {
        openMenu(false);
        activeIndex = filtered.length > 0 ? filtered.length - 1 : -1;
      } else if (filtered.length > 0) {
        activeIndex = activeIndex > 0 ? activeIndex - 1 : filtered.length - 1;
      }
      scrollActiveIntoView();
      return;
    }
    if (event.key === 'Enter' && open && activeIndex >= 0 && activeIndex < filtered.length) {
      event.preventDefault();
      event.stopPropagation();
      pickOption(filtered[activeIndex]);
      return;
    }
    if (event.key === 'Escape' && open) {
      event.preventDefault();
      event.stopPropagation();
      closeMenu();
      return;
    }
    if (event.key === 'Tab' && open) {
      closeMenu();
    }
  }

  function handleInput(event: Event) {
    const raw = (event.currentTarget as HTMLInputElement).value;
    onValueChange(raw);
    if (!open && options.length > 0) {
      openMenu(true);
    } else {
      filtering = true;
      activeIndex = -1;
      computePopupPosition();
    }
  }

  function handleFocusOut(event: FocusEvent) {
    const next = event.relatedTarget as Node | null;
    if (next && (inputEl?.contains(next) || listEl?.contains(next))) return;
    closeMenu();
  }

  $effect(() => {
    if (!open || typeof window === 'undefined') return;
    const onViewportChange = (evt: Event) => {
      if (evt.type === 'scroll' && listEl && evt.target instanceof Node && listEl.contains(evt.target)) {
        return;
      }
      computePopupPosition();
    };
    const onDocMousedown = (evt: MouseEvent) => {
      const target = evt.target as Node | null;
      if (!target) return;
      if (inputEl?.contains(target) || listEl?.contains(target)) return;
      if ((target as Element).closest?.(`[data-combo-toggle="${listboxId}"]`)) return;
      closeMenu();
    };
    window.addEventListener('resize', onViewportChange);
    window.addEventListener('scroll', onViewportChange, true);
    document.addEventListener('mousedown', onDocMousedown);
    return () => {
      window.removeEventListener('resize', onViewportChange);
      window.removeEventListener('scroll', onViewportChange, true);
      document.removeEventListener('mousedown', onDocMousedown);
    };
  });
</script>

<div class="lib-combo" class:lib-combo-compact={compact} data-library-combobox onfocusout={handleFocusOut}>
  <input
    bind:this={inputEl}
    {id}
    type="text"
    role="combobox"
    autocomplete="off"
    spellcheck="false"
    aria-autocomplete="list"
    aria-expanded={open}
    aria-controls={open ? listboxId : undefined}
    aria-activedescendant={open && activeIndex >= 0 ? `${listboxId}-opt-${activeIndex}` : undefined}
    aria-label={ariaLabel}
    aria-invalid={ariaInvalid ? 'true' : undefined}
    data-column={dataColumn}
    data-help-field={dataHelpField}
    class={`${className} lib-combo-input`}
    class:lib-combo-unmatched={isUnmatched}
    {value}
    {placeholder}
    {disabled}
    {readonly}
    title={tooltip || undefined}
    oninput={handleInput}
    onkeydown={handleKeydown}
    onfocus={() => onOpen?.()}
  />
  {#if !disabled && !readonly}
    <button
      type="button"
      tabindex="-1"
      class="lib-combo-toggle"
      data-combo-toggle={listboxId}
      aria-label={ariaLabel ? `Show options for ${ariaLabel}` : 'Show code options'}
      aria-expanded={open}
      onmousedown={(e) => {
        e.preventDefault();
        if (open) {
          closeMenu();
        } else {
          openMenu(false);
          inputEl?.focus();
        }
      }}
    >
      <ChevronDown size={compact ? 11 : 12} aria-hidden="true" />
    </button>
  {/if}

  {#if open}
    <ul
      bind:this={listEl}
      id={listboxId}
      role="listbox"
      class="lib-combo-menu"
      style={menuStyle}
      data-library-combobox-menu
    >
      {#if filtered.length === 0}
        <li class="lib-combo-empty" role="presentation">
          {#if value.trim()}
            No standard code matches "{value.trim()}" — press Tab or keep typing to save custom code.
          {:else}
            No standard codes loaded. Type any code directly.
          {/if}
        </li>
      {:else}
        {#each filtered as opt, idx (`${opt.code}\u0000${opt.description ?? ''}\u0000${idx}`)}
          <li
            id={`${listboxId}-opt-${idx}`}
            role="option"
            aria-selected={opt.code.toLowerCase() === value.trim().toLowerCase()}
            class="lib-combo-option"
            class:is-active={idx === activeIndex}
            class:is-selected={opt.code.toLowerCase() === value.trim().toLowerCase()}
            data-option-index={idx}
            onmouseenter={() => {
              activeIndex = idx;
            }}
            onmousedown={(e) => {
              e.preventDefault();
              pickOption(opt);
            }}
          >
            <span class="lib-combo-code">{opt.code}</span>
            {#if opt.description}
              <span class="lib-combo-desc">— {opt.description}</span>
            {/if}
          </li>
        {/each}
      {/if}
    </ul>
  {/if}
</div>

<style>
  .lib-combo {
    position: relative;
    display: flex;
    align-items: stretch;
    width: 100%;
    min-width: 0;
  }

  .lib-combo-input {
    padding-right: 1.3rem !important;
  }

  .lib-combo-compact .lib-combo-input {
    padding-right: 1.1rem !important;
  }

  .lib-combo-unmatched {
    border-style: dashed;
  }

  .lib-combo-toggle {
    position: absolute;
    top: 1px;
    right: 1px;
    bottom: 1px;
    width: 1.15rem;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 0;
    border-left: 1px solid var(--vpro-border);
    background: transparent;
    color: var(--vpro-ink-secondary);
    cursor: pointer;
    padding: 0;
    border-radius: 0 2px 2px 0;
  }

  .lib-combo-compact .lib-combo-toggle {
    width: 0.95rem;
  }

  .lib-combo-toggle:hover {
    background: var(--vpro-navy-tint);
    color: var(--vpro-navy);
  }

  .lib-combo-menu {
    z-index: 90;
    margin: 0;
    padding: 0.2rem 0;
    list-style: none;
    overflow-y: auto;
    background: var(--vpro-surface, #ffffff);
    border: 1px solid var(--vpro-navy);
    border-radius: 4px;
    box-shadow: var(--vpro-shadow-lg, 0 8px 20px rgba(0, 0, 0, 0.16));
    font-size: 0.74rem;
    line-height: 1.3;
    text-align: left;
  }

  .lib-combo-option {
    display: flex;
    align-items: baseline;
    gap: 0.35rem;
    padding: 0.26rem 0.5rem;
    cursor: pointer;
    color: var(--vpro-ink);
  }

  .lib-combo-option.is-active,
  .lib-combo-option:hover {
    background: var(--vpro-navy-tint);
    color: var(--vpro-navy);
  }

  .lib-combo-option.is-selected {
    font-weight: 600;
    background: var(--vpro-surface-subtle);
  }

  .lib-combo-option.is-selected.is-active {
    background: var(--vpro-navy-tint);
  }

  .lib-combo-code {
    font-family: var(--vpro-font-mono, monospace);
    font-weight: 700;
    color: var(--vpro-navy);
    white-space: nowrap;
    flex-shrink: 0;
  }

  .lib-combo-desc {
    color: var(--vpro-ink-secondary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    min-width: 0;
  }

  .lib-combo-empty {
    padding: 0.35rem 0.55rem;
    color: var(--vpro-ink-muted);
    font-style: italic;
    font-size: 0.72rem;
  }
</style>
