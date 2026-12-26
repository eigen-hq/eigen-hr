<script lang="ts">
  // The accounts of a team at a glance, by name: each against its own limit,
  // never against another person.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, go, t, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import { api } from "../api.ts";
  import { account } from "../words.ts";
  let { me }: { me: Me } = $props();
  const all = data(() => api.listHoursAccounts({}), ["days", "absences", "extras", "corrections", "people", "terms", "settings"]);
  const people = $derived((all.value?.people ?? []).filter((p) => !p.hourly));
  const share = (p: (typeof people)[number]) => Math.min(1, Math.abs(p.balance) / Math.max(60, p.limit)) * 50;
</script>

{#if people.length}
  <section class="card">
    <h2 class="ct"><Icon name="team" />{me.more.hr ? t("Zeitkonten", "Time accounts") : t("Zeitkonten im Team", "Time accounts in the team")}<span class="end">{t("Stand heute", "as of today")}</span></h2>
    {#if all.value?.says?.length}<p class="says small">{all.value.says.join(" ")}</p>{/if}
    <div class="all">
      {#each people as p (p.person)}
        <button class="row" onclick={() => go(`/time?person=${p.person}&account=1`)}>
          <Avatar name={p.name} size={32} />
          <span class="mid"><span class="cut">{p.name}{#if p.over}<small>{t("über der Grenze", "over the limit")}</small>{/if}</span><span class="line"><i class:minus={p.balance < 0} style:width="{share(p)}%"></i></span></span>
          <b>{account(p.balance)}</b>
        </button>
      {/each}
    </div>
  </section>
{/if}

<style>
  .all {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 17.5rem), 1fr));
    gap: 2px 16px;
    margin: 0 -12px;
  }
  .row {
    text-align: left;
    font-variant-numeric: tabular-nums;
  }
  .mid {
    display: grid;
    gap: 6px;
  }
  small {
    margin-left: 8px;
    color: var(--t2);
  }
  .says {
    margin-bottom: 8px;
  }
  b {
    min-width: 4.75rem;
    font-weight: 600;
    text-align: right;
  }
  /* From the middle: more to the right, less to the left, full at the person's own limit. */
  .line {
    position: relative;
    height: 6px;
    border-radius: 9px;
    background: var(--field);
  }
  i {
    position: absolute;
    left: 50%;
    height: 100%;
    min-width: 2px;
    border-radius: 0 9px 9px 0;
    background: var(--light);
  }
  i.minus {
    right: 50%;
    left: auto;
    border-radius: 9px 0 0 9px;
    background: var(--mute);
  }
</style>
