export const demo = {
  email: "linh@example.test",
  name: "Linh",
  verificationCode: "123456",
  cooldownMs: 60000,
  delayMs: 350,
};
export const scenarioNames = {
  normal: "normal",
  error: "simulateError",
  expired: "expiredScenario",
  "google-email": "googleEmail",
  "google-link": "googleLink",
  admin: "adminScenario",
  business: "businessScenario",
};
export function createInitialState(email = "") {
  return {
    email,
    name: demo.name,
    password: "",
    tags: [],
    saved: [],
    signed: false,
    role: "member",
    profileTab: "account",
    linking: false,
    scenario: "normal",
    message: "",
    cooldown: 0,
    googlePending: false,
  };
}
