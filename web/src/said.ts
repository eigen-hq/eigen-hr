// The line after something was done, with the way back that fits it. Most
// things the log takes back. What reached somebody has a way of its own, or
// none, and then no button promises one.
import { t, tell, wrong } from "@cell/app";
import { api } from "./api.ts";

type Id = { id: string };
/** A test keeps this in step with the operations. */
const ways: Record<string, ((out: never) => Promise<unknown>) | null> = {
  askLeave: (a: Id) => api.cancelAbsence({ id: a.id }),
  openJob: (j: Id) => api.closeJob({ id: j.id }),
  decideLeave: null, // a yes to leave binds the company, and a no has been read
  payTo: null,
  handOverMonth: null,
  keepClosing: null,
  openClock: null,
  cancelClosing: null,
  closeClock: null,
  newClockLink: null,
  newClockCode: null,
  newCalendarLink: null,
  keepCalendar: null,
  agreePaper: null,
  sendPaper: null,
  mailApplicant: null,
  offerInterview: null,
  remindInterview: null,
  cancelInterview: null,
  deleteApplicant: null,
  tellPayroll: null,
  tellPayrollOfChild: null,
  sendMailAgain: null,
  dropMail: null,
  openAccount: null,
  closeAccount: null,
  publishPlan: null,
  askForCover: null,
  takeShift: null, // whoever has it offers it to the others
  connectJobMail: null,
  askPayrollOffice: null,
  handOutConfirmation: null,
  handOutRaises: null,
  remindAbout: null,
  proposeOneOnOne: (a: Id) => api.dropOneOnOne({ id: a.id }),
  askForOneOnOne: (a: Id) => api.dropOneOnOne({ id: a.id }),
  moveOneOnOne: null, // the other one has read the day, and another one is a press away
  dropOneOnOne: null,
  keepThoughts: null,
  keepAgreements: null, // the other one says yes or changes it
  confirmAgreements: null,
  tickAgreement: (a: Id & { done?: string }) => api.tickAgreement({ id: a.id, done: !a.done }),
};

/** Says that op is done, with the way back it has. out is what it answered. */
export function done(op: string, text: string, out?: unknown) {
  if (!(op in ways)) return tell(text, { undo: true });
  const back = ways[op];
  if (!back) return tell(text);
  tell(text, {
    button: {
      label: t("Rückgängig", "Undo"),
      press: () => void back(out as never).then(() => tell(t("Zurückgenommen.", "Taken back.")), wrong),
    },
  });
}
