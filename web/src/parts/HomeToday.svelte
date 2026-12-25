<script lang="ts">
  // Where one works today, with one press, and the days that are always the
  // same. It is there only where people work from home at all.
  import Icon from "@cell/ui/Icon.svelte";
  import { Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api } from "../api.ts";
  import HomeSheet from "./HomeSheet.svelte";
  let { day, now, again }: { day: string; now: boolean; again: () => void } = $props();
  let open = $state(false);
  const doing = new Doing();
  let said = $state<boolean>(); // shows at once what was pressed
  const home = $derived(said ?? now);
  const keep = (to: boolean) => to !== home && doing.do(async () => ((said = to), await api.workFromHome({ [to ? "home" : "here"]: [day] }).finally(() => again()), (said = undefined)), true);
</script>

<div class="where">
  <span>{t("Heute arbeitest du", "Today you work")}</span>
  <div class="seg" role="radiogroup" aria-label={t("Wo arbeitest du heute?", "Where do you work today?")}>
    <button type="button" role="radio" aria-checked={!home} onclick={() => keep(false)}>{t("vor Ort", "on site")}</button>
    <button type="button" role="radio" aria-checked={home} onclick={() => keep(true)}><Icon name="home" size={13} />{t("zu Hause", "at home")}</button>
  </div>
  <button class="lk" onclick={() => (open = true)}>{t("Andere Tage", "Other days")}</button>
</div>
{#if doing.fault}<Fault fault={doing.fault} small />{/if}
{#if open}<HomeSheet onclose={() => (open = false)} ondone={again} />{/if}

<style>
  .where {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 14px;
    margin-top: 18px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .seg > button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
</style>
