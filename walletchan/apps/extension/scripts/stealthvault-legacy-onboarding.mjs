import { randomUUID } from "node:crypto";

// The pinned 0.1.1 worker reads the privacy database during startup. It rejects
// onblocked even though Chrome still queues the deletion. A second begin queues
// behind it. Bound both replies so an open connection cannot hang the job.
export async function beginLegacyOnboarding(page) {
  await page.getByRole("button", { name: "Connect StealthVault desktop" }).waitFor();
  const message = { type: "beginOnboardingInitialization", initializationId: randomUUID() };
  let timer;
  const deadline = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error("Timed out starting 0.1.1 onboarding")), 10_000);
  });
  const begin = () => Promise.race([
    page.evaluate(request => chrome.runtime.sendMessage(request), message),
    deadline,
  ]);
  try {
    let reply = await begin();
    if (reply?.success === false && reply.error === "Privacy operation reset blocked") {
      console.warn("0.1.1 privacy reset blocked. Retrying initialization once before creating credentials.");
      reply = await begin();
    }
    if (reply?.success !== true || reply.initializationId !== message.initializationId) {
      throw new Error(reply?.error || "Could not start the 0.1.1 onboarding session");
    }
    return reply.initializationId;
  } finally {
    clearTimeout(timer);
  }
}
