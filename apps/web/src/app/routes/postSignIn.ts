import { hasPendingInvitation } from "@/features/groups";
import { consumePendingPlaceReturn } from "@/features/places";

/**
 * Every successful sign-in chooses its destination here: a pending place
 * return from Place Details takes precedence, then a pending group invitation,
 * and Account otherwise.
 */
export function postSignInPath() {
  const placeReturn = consumePendingPlaceReturn();
  if (placeReturn) return placeReturn;
  return hasPendingInvitation() ? "/join" : "/account";
}
