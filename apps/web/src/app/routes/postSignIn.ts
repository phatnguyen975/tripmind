import { hasPendingInvitation } from "@/features/groups";
import { consumePendingPlaceReturn } from "@/features/places";
import { consumePendingMomentsReturn } from "@/features/publishing";

/**
 * Every successful sign-in chooses its destination here: a pending place
 * return from Place Details takes precedence, then a pending Moments return,
 * then a pending group invitation, and Account otherwise.
 */
export function postSignInPath() {
  const placeReturn = consumePendingPlaceReturn();
  // Both returns are read, so a stale one never applies to a later sign-in.
  const momentsReturn = consumePendingMomentsReturn();
  if (placeReturn) return placeReturn;
  if (momentsReturn) return momentsReturn;
  return hasPendingInvitation() ? "/join" : "/account";
}
