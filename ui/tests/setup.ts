import "@testing-library/jest-dom/vitest"
import { MotionGlobalConfig } from "framer-motion"

// happy-dom cancels the Web Animations that modals and toasts start, which rejects their promises
MotionGlobalConfig.skipAnimations = true
