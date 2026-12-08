import type { ReactNode } from "react";
import { Panel } from "@/shared/ui";

/** A state page body: a heading, an explanation and the next action. */
export function PlanStatePanel({
  title,
  body,
  action,
  role,
}: {
  title: string;
  body: string;
  action: ReactNode;
  role?: "alert";
}) {
  return (
    <Panel role={role} className="max-w-xl space-y-3">
      <h2 className="text-xl font-bold">{title}</h2>
      <p>{body}</p>
      <div>{action}</div>
    </Panel>
  );
}
