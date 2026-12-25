// The app's operations with their types, straight from its own description.
import { ops } from "@cell/app";
import type { components, paths } from "./openapi.d.ts";

export const api = ops<paths>();
type S = components["schemas"];
type Out<P extends keyof paths> = paths[P] extends { post: { responses: { 200: { content: { "application/json": infer O } } } } } ? O : never;
type In<P extends keyof paths> = paths[P] extends { post: { requestBody: { content: { "application/json": infer B } } } } ? B : never;

export type Today = Out<"/api/getToday">;
export type Wait = Today["waits"][number];
export type Act = NonNullable<Wait["do"]>;
export type Sheet = Out<"/api/getDays">;
export type Day = Sheet["days"][number];
export type Stretch = { from: number; to: number };
export type Project = Out<"/api/listProjects">["projects"][number];
export type Mate = Out<"/api/listStaff">["people"][number];
export type File = Out<"/api/getPerson">;
export type Terms = File["terms"][number];
export type Paper = Out<"/api/getPaper">;
export type Absence = File["absences"][number];
export type LeaveYear = Out<"/api/getLeave">;
export type Step = File["steps"][number];
export type Away = Out<"/api/listAway">["away"][number];
export type FreeDay = Out<"/api/listAway">["holidays"][number];
export type Job = Out<"/api/listJobs">["jobs"][number];
export type Applicant = Out<"/api/getApplicant">;
export type Month = Out<"/api/getMonth">;
export type Rules = Out<"/api/getRules">;
export type Entered = Out<"/api/readStaffList">["people"][number];
export type AskLeave = In<"/api/askLeave">;
export type LeaveLook = Out<"/api/lookAtLeave">;
export type Overview = Out<"/api/getProofs">;
export type Topic = Overview["topics"][number];
export type Need = Out<"/api/getPersonProofs">["proofs"][number];
export type Told = Out<"/api/getBriefing">;
export type { S as Schemas };
