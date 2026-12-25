<script lang="ts">
  // The paper that says the state recognizes a course: one photo. What the
  // course is called is read off it.
  import Icon from "@cell/ui/Icon.svelte";
  import { onDestroy } from "svelte";
  import { Doing, t, upload } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api } from "../api.ts";
  let { file = $bindable(), title = $bindable("") }: { file?: number; title?: string } = $props();
  const doing = new Doing();
  // Shown from the phone itself: nobody opens a file on the server before it
  // belongs to a wish.
  let shot = $state("");
  const show = (x?: File) => (URL.revokeObjectURL(shot), (shot = x?.type.startsWith("image/") ? URL.createObjectURL(x) : ""));
  onDestroy(() => URL.revokeObjectURL(shot));
  const take = (e: Event) => {
    const box = e.currentTarget as HTMLInputElement, x = box.files?.[0];
    if (!x) return;
    void doing.do(async () => {
      const id = (await upload(x)).id;
      show(x);
      file = id;
      // Nothing hangs on it: without a model the name is typed. What somebody
      // typed while it was read stays.
      const read = title ? "" : (await api.readProof({ file: id, kind: "training" }).catch(() => undefined))?.title;
      title ||= read ?? "";
      box.value = "";
    }, true);
  };
</script>

<label class="drop" class:has={!!file}>
  {#if shot}<img src={shot} alt={t("Dein Foto", "Your photo")} />{:else}<Icon name={file ? "check" : "clip"} size={20} />{/if}
  <span>
    <b>{doing.now ? t("Ich lese kurz", "Reading it") : file ? t("Die Anerkennung ist dabei", "The recognition is with it") : t("Foto von der Anerkennung", "Photo of the recognition")}</b>
    <small>{file ? t("Zum Tauschen noch einmal tippen.", "Press again to change it.") : t("Sie kommt vom Anbieter des Kurses.", "It comes from who runs the course.")}</small>
  </span>
  <input type="file" class="vh" accept="image/*,application/pdf" onchange={take} />
</label>
{#if doing.fault}<Fault fault={doing.fault} small />{/if}

<style>
  .drop {
    display: flex;
    align-items: center;
    gap: 14px;
    min-height: 64px;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .drop:hover {
    background: var(--tint2);
  }
  .drop:focus-within {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  span {
    display: grid;
    gap: 2px;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  img {
    width: 40px;
    height: 40px;
    border-radius: 8px;
    object-fit: cover;
  }
</style>
