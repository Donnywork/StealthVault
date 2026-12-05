import { Box, Image } from "@chakra-ui/react";
import { CheckIcon, LockIcon, WarningIcon } from "@chakra-ui/icons";
import type { ReactNode } from "react";
import type { UnlockMascotState } from "./unlockMascotState";

export default function UnlockMascotSpotlight({ state, badge = <LockIcon boxSize="16px" /> }: { state: UnlockMascotState; badge?: ReactNode }) {
  const statusBadge = state === "invalid" ? <WarningIcon /> : state === "success" ? <CheckIcon /> : badge;
  return (
    <Box position="relative" boxSize="clamp(100px, 30vw, 140px)" mx="auto" aria-hidden="true">
      <Image src="/stealthvault-icon.png" alt="" boxSize="full" objectFit="contain" />
      <Box
        position="absolute"
        right="1"
        bottom="1"
        display="grid"
        placeItems="center"
        boxSize="32px"
        border="1px solid"
        borderColor="border.subtle"
        borderRadius="full"
        bg="surface.base"
        color={state === "invalid" ? "status.error.fg" : "text.primary"}
      >
        {statusBadge}
      </Box>
    </Box>
  );
}
