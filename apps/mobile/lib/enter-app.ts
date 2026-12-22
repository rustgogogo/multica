import { router, type Href } from "expo-router";

/**
 * Navigate into the signed-in app after a successful sign-in, dropping the
 * auth screens (login / verify / scan) from history so a back swipe can never
 * return to the login page.
 */
export function enterApp(href: Href): void {
  if (router.canDismiss()) router.dismissAll();
  router.replace(href);
}
