import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import {
  FeedbackBanner,
  FormField,
  FormSummary,
  PasswordField,
} from "@/shared/ui";

describe("Shared form primitives", () => {
  it("associates label, hint, and error via aria-describedby and aria-invalid", () => {
    render(
      <FormField
        id="email"
        label="Email"
        required
        hint="Use your account email."
        error="Enter a valid email address."
      >
        {(inputProps) => <input type="email" {...inputProps} />}
      </FormField>,
    );

    const input = screen.getByLabelText(/Email/);
    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(input).toHaveAccessibleDescription(
      "Use your account email. Enter a valid email address.",
    );
  });

  it("toggles password visibility with an accessible button", async () => {
    const user = userEvent.setup();
    render(
      <PasswordField
        id="password"
        label="Password"
        required
        showLabel="Show password"
        hideLabel="Hide password"
      />,
    );

    const input = screen.getByLabelText(/Password/);
    expect(input).toHaveAttribute("type", "password");

    const toggle = screen.getByRole("button", { name: "Show password" });
    await user.click(toggle);

    expect(input).toHaveAttribute("type", "text");
    expect(
      screen.getByRole("button", { name: "Hide password" }),
    ).toBeInTheDocument();
  });

  it("renders FormSummary and FeedbackBanner with accessible roles", () => {
    render(
      <>
        <FormSummary
          title="Check the highlighted fields"
          errors={[{ id: "email", message: "Enter a valid email." }]}
        />
        <FeedbackBanner tone="error" message="Sign-in failed." />
      </>,
    );

    const alerts = screen.getAllByRole("alert");
    expect(alerts[0]).toHaveTextContent("Check the highlighted fields");
    expect(alerts[1]).toHaveTextContent("Sign-in failed.");
  });
});
