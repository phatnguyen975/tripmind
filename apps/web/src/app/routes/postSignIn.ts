import { hasPendingInvitation } from "@/features/groups";

/**
 * Every successful sign-in chooses its destination here: the invitation page
 * while an invitation is pending in this tab, and Account otherwise.
 */
export function postSignInPath() {
  return hasPendingInvitation() ? "/join" : "/account";
}
