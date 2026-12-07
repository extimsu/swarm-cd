import { ChakraProvider, useColorMode } from "@chakra-ui/react"
import { fireEvent, render, screen } from "@testing-library/react"
import React from "react"
import ColorToggleButton from "../../src/components/ColorToggleButton"

function ColorModeProbe(): React.ReactElement {
  const { colorMode } = useColorMode()
  return <span data-testid="color-mode">{colorMode}</span>
}

describe("ColorToggleButton", () => {
  it("toggles between light and dark mode and swaps its icon", () => {
    render(
      <>
        <ColorToggleButton />
        <ColorModeProbe />
      </>,
      { wrapper: ChakraProvider }
    )
    const button = screen.getByRole("button", { name: "Toggle color mode" })
    const mode = screen.getByTestId("color-mode")
    const lightIcon = button.innerHTML

    expect(mode).toHaveTextContent("light")

    fireEvent.click(button)
    expect(mode).toHaveTextContent("dark")
    expect(button.innerHTML).not.toBe(lightIcon)

    fireEvent.click(button)
    expect(mode).toHaveTextContent("light")
    expect(button.innerHTML).toBe(lightIcon)
  })

  it("forwards props to the button", () => {
    render(<ColorToggleButton isDisabled aria-label="Switch theme" />, { wrapper: ChakraProvider })

    expect(screen.getByRole("button", { name: "Switch theme" })).toBeDisabled()
  })
})
