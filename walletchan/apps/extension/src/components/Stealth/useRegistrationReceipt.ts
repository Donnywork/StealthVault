import { useEffect, useState } from "react";
import type { CheckedReceipt } from "./receiptStatus";
import type { Wallet } from "./useStealthWallet";

/** Follow the saved hash while Receive is visible. The worker verifies and saves the receipt. */
export function useRegistrationReceipt({ call, refresh }: Wallet, hash?: string) {
  const [observation, setObservation] = useState<CheckedReceipt>();
  const [delayed, setDelayed] = useState(false);

  useEffect(() => {
    setObservation(undefined);
    setDelayed(false);
    if (!hash) return;
    let active = true;
    let checking = false;
    let timer: number | undefined;
    let delay = 4_000;

    const check = async () => {
      if (!active || checking || document.hidden) return;
      window.clearTimeout(timer);
      checking = true;
      try {
        const result = await call<CheckedReceipt>("checkReceipt", { hash });
        if (!active) return;
        setObservation(result);
        setDelayed(false);
        if (result.status !== "pending") {
          await refresh();
          return;
        }
        delay = 4_000;
      } catch {
        if (!active) return;
        setDelayed(true);
        delay = Math.min(delay * 2, 16_000);
      } finally {
        checking = false;
      }
      if (active) timer = window.setTimeout(check, delay);
    };

    void check();
    document.addEventListener("visibilitychange", check);
    window.addEventListener("focus", check);
    return () => {
      active = false;
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", check);
      window.removeEventListener("focus", check);
    };
  }, [call, refresh, hash]);

  return { receipt: observation?.hash === hash ? observation : undefined, delayed };
}
