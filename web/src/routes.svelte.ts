// The pages by the first word of their address. Today comes with the program;
// each other one is fetched when it is opened, or beforehand while nobody
// needs the line, so opening one later takes no time.
import type { Component } from "svelte";

// Every page takes what its route gives it.
type Page = Component<any>;
const from = {
  time: () => import("./pages/Time.svelte"),
  plan: () => import("./pages/Plan.svelte"),
  leave: () => import("./pages/Leave.svelte"),
  team: () => import("./pages/Team.svelte"),
  person: () => import("./pages/Person.svelte"),
  people: () => import("./pages/People.svelte"),
  proofs: () => import("./pages/Proofs.svelte"),
  oneonone: () => import("./pages/OneOnOne.svelte"),
  read: () => import("./pages/Read.svelte"),
  paper: () => import("./pages/Paper.svelte"),
  payslip: () => import("./pages/Payslip.svelte"),
  confirmation: () => import("./pages/Confirmation.svelte"),
  job: () => import("./pages/Job.svelte"),
  jobs: () => import("./pages/Jobs.svelte"),
  applicant: () => import("./pages/Applicant.svelte"),
  raise: () => import("./pages/Raise.svelte"),
  payroll: () => import("./pages/Payroll.svelte"),
  accident: () => import("./pages/Accident.svelte"),
  accidents: () => import("./pages/Accidents.svelte"),
  settings: () => import("./pages/Settings.svelte"),
};
export type Name = keyof typeof from;

class Pages {
  got = $state.raw<Partial<Record<Name, Page>>>({});
}
export const pages = new Pages();
const asked = new Map<Name, Promise<void>>();
/** Fetches a page once. */
export function fetchPage(n: Name): Promise<void> {
  let p = asked.get(n);
  if (!p) {
    p = from[n]().then((m) => void (pages.got = { ...pages.got, [n]: m.default as Page }));
    asked.set(n, p);
    p.catch(() => asked.delete(n));
  }
  return p;
}
