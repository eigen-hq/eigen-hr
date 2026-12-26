// Whoever hires in one sentence reads the contract next: the app writes it
// along with the hire, and once the assistant is done it opens by itself, with
// its gaps marked or with its yes on the page.
import { at, call, data, go, talk } from "@cell/app";
import { api } from "./api.ts";

type Acts = { acts: { at: string; op: string; ref?: string; via: string; undone?: number }[] };
let said = $state<{ at: string; path: string }>();

/** The sentence is on its way to the assistant. */
export const hired = () => void (said = { at: new Date(Date.now() - 2000).toISOString(), path: at.path });

/** Runs as long as the app does. */
export function contractOpens() {
  const laid = data(async () => {
    if (!said) return;
    const { acts } = await call<Acts>("listLog", { by: "me", via: "chat", limit: 10 });
    const hire = acts.find((a) => a.op === "hirePerson" && !a.undone && a.at >= said!.at);
    if (hire?.ref) return (await api.getPerson({ person: hire.ref.replace("person/", "") })).papers.find((p) => p.kind === "contract" && p.state === "draft")?.id;
  }, ["people", "papers"]);
  $effect(() => {
    if (!said || talk.busy) return;
    if (at.path !== said.path) said = undefined; // they are somewhere else by now
    else if (laid.value) {
      said = undefined;
      talk.fold();
      void go("/papers/" + laid.value);
    }
  });
}
