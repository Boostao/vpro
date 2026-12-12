<script lang="ts">
  import { CheckCircle2, ChevronRight, Compass, RotateCcw, ShieldCheck } from '@lucide/svelte';
  import { formatTourViewLabel, type HelpTour } from './helpSystem';

  let {
    tours,
    currentView = 'home',
    activeProject,
    loading,
    error,
    completedTourTitle,
    onresetsample,
    onstarttour,
  }: {
    tours: HelpTour[];
    currentView?: string;
    activeProject: string;
    loading: boolean;
    error: string;
    completedTourTitle: string;
    onresetsample?: () => Promise<void> | void;
    onstarttour: (tourId: string) => void;
  } = $props();

  const recommendedTours = $derived(
    tours.filter((t) => Array.isArray(t.views) && currentView && t.views.includes(currentView))
  );
  const hasTaskCategory = $derived(tours.some((t) => t.category === 'task'));
  const coreTours = $derived(tours.filter((t) => t.category !== 'task'));
  const taskTours = $derived(tours.filter((t) => t.category === 'task'));
</script>

{#snippet tourCard(tour: HelpTour)}
  <article
    data-tour-card={tour.id}
    class="flex flex-col justify-between rounded border border-vpro-border border-t-[3px] border-t-vpro-navy bg-white p-3.5"
  >
    <div class="space-y-1.5">
      <div class="flex items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-1.5">
          <span class="rounded bg-vpro-canvas px-2 py-0.5 font-mono text-[11px] font-semibold text-vpro-navy">
            {tour.duration}
          </span>
          <span
            class="rounded border px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase {tour.category === 'task'
              ? 'border-vpro-gold bg-amber-50/70 text-vpro-navy'
              : 'border-vpro-border bg-vpro-canvas text-vpro-ink-secondary'}"
          >
            {tour.category === 'task' ? '60s Task' : 'Core'}
          </span>
        </div>
        <span class="font-mono text-[11px] text-vpro-ink-secondary">{tour.steps.length} steps</span>
      </div>
      <h3 class="text-sm font-bold text-vpro-navy">{tour.title}</h3>
      <p class="text-xs leading-relaxed text-vpro-ink-secondary">{tour.description}</p>
    </div>

    <button
      type="button"
      data-start-tour={tour.id}
      class="mt-3 inline-flex w-full items-center justify-center gap-1.5 rounded bg-vpro-navy px-3 py-2 text-xs font-semibold text-white hover:bg-vpro-navy-dark"
      onclick={() => onstarttour(tour.id)}
    >
      Start Walkthrough <ChevronRight size={14} />
    </button>
  </article>
{/snippet}

<div class="space-y-4 overflow-y-auto p-5 text-xs">
  {#if error}
    <p role="alert" class="rounded border border-vpro-error bg-vpro-error-bg p-2.5 text-vpro-error">{error}</p>
  {/if}
  {#if completedTourTitle}
    <div
      role="status"
      class="flex items-center gap-2 rounded border border-vpro-success bg-vpro-success-bg p-3 text-vpro-forest"
    >
      <CheckCircle2 size={16} />
      <span>
        Completed <strong>{completedTourTitle}</strong>. Choose another walkthrough below or close to continue working.
      </span>
    </div>
  {/if}

  <div class="flex flex-wrap items-center justify-between gap-2 rounded border border-vpro-border bg-vpro-canvas p-3">
    <div class="flex items-center gap-2">
      <ShieldCheck size={16} class="shrink-0 text-vpro-success" />
      <span>
        Active project: <strong class="font-mono text-vpro-navy">{activeProject}</strong>. Walkthroughs navigate
        read-only views safely without changing user databases.
      </span>
    </div>
    {#if activeProject !== 'Sample' && onresetsample}
      <button
        type="button"
        data-tour-switch-sample
        class="inline-flex items-center gap-1 rounded border border-vpro-navy bg-white px-2.5 py-1.5 text-xs font-semibold text-vpro-navy hover:bg-vpro-navy-tint"
        onclick={() => void onresetsample()}
      >
        <RotateCcw size={12} /> Switch to Sample
      </button>
    {/if}
  </div>

  {#if loading}
    <p role="status" class="text-vpro-ink-secondary">Loading guided tour definitions...</p>
  {:else}
    {#if recommendedTours.length > 0}
      <section
        data-tour-recommended
        aria-label="Recommended tours for current view"
        class="space-y-2 rounded border border-vpro-gold bg-amber-50/50 p-3"
      >
        <div class="flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-wide text-vpro-navy">
          <Compass size={13} class="text-vpro-navy" />
          Recommended for {formatTourViewLabel(currentView)}
        </div>
        <div class="flex flex-wrap gap-2">
          {#each recommendedTours as rec (rec.id)}
            <button
              type="button"
              data-recommended-tour={rec.id}
              class="inline-flex items-center gap-1.5 rounded border border-vpro-navy bg-white px-2.5 py-1.5 text-xs font-semibold text-vpro-navy hover:bg-vpro-navy hover:text-white"
              onclick={() => onstarttour(rec.id)}
            >
              {rec.title}
              <span class="font-mono text-[10px] opacity-80">{rec.duration}</span>
              <ChevronRight size={13} />
            </button>
          {/each}
        </div>
      </section>
    {/if}

    {#if hasTaskCategory}
      {#if coreTours.length > 0}
        <section class="space-y-2">
          <h3 class="font-mono text-[11px] font-bold uppercase tracking-wide text-vpro-ink-secondary">
            Core Workflows ({coreTours.length})
          </h3>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {#each coreTours as tour (tour.id)}
              {@render tourCard(tour)}
            {/each}
          </div>
        </section>
      {/if}
      {#if taskTours.length > 0}
        <section class="space-y-2">
          <h3 class="font-mono text-[11px] font-bold uppercase tracking-wide text-vpro-ink-secondary">
            Task Micro-Tours ({taskTours.length})
          </h3>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {#each taskTours as tour (tour.id)}
              {@render tourCard(tour)}
            {/each}
          </div>
        </section>
      {/if}
    {:else}
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        {#each tours as tour (tour.id)}
          {@render tourCard(tour)}
        {/each}
      </div>
    {/if}
  {/if}
</div>
