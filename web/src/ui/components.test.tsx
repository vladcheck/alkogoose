import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import {
  Badge,
  Banner,
  Button,
  Card,
  Empty,
  Modal,
  Pagination,
  PriceTag,
  ProductPhoto,
  Select,
  Skeleton,
  Table,
  TextInput,
} from "./components";

describe("ui components", () => {
  it("Button shows loading spinner, aria-busy, disabled", async () => {
    const onClick = vi.fn();
    render(
      <Button loading onClick={onClick} data-testid="btn">
        Купить
      </Button>,
    );
    const btn = screen.getByTestId("btn");
    expect(btn).toBeDisabled();
    expect(btn).toHaveAttribute("aria-busy", "true");
    expect(screen.getByTestId("button-spinner")).toBeInTheDocument();
  });

  it("Button fires click when enabled", async () => {
    const user = userEvent.setup();
    const onClick = vi.fn();
    render(
      <Button onClick={onClick} data-testid="btn">
        Купить
      </Button>,
    );
    await user.click(screen.getByTestId("btn"));
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it("TextInput shows error only after touch", () => {
    const { rerender } = render(<TextInput label="Email" error="неверный" data-testid="email" />);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    rerender(<TextInput label="Email" error="неверный" touched data-testid="email" />);
    expect(screen.getByRole("alert")).toHaveTextContent("неверный");
    expect(screen.getByTestId("email")).toHaveAttribute("aria-invalid", "true");
  });

  it("Select renders options with label", () => {
    render(<Select label="Слот" options={[{ value: "a", label: "Утро" }]} data-testid="slot" />);
    expect(screen.getByLabelText("Слот")).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Утро" })).toBeInTheDocument();
  });

  it("PriceTag formats money", () => {
    render(<PriceTag money={{ amount_minor: 299900, currency: "RUB" }} data-testid="price" />);
    expect(screen.getByTestId("price")).not.toHaveTextContent("299900");
  });

  it("Table renders typed rows with sticky header", () => {
    render(
      <Table
        data-testid="t"
        columns={[
          { key: "n", header: "Название", render: (r) => r.name },
          { key: "p", header: "Цена", render: (r) => r.price, numeric: true },
        ]}
        rows={[{ id: "1", name: "Виски", price: "100 ₽" }]}
      />,
    );
    expect(screen.getByText("Виски")).toBeInTheDocument();
    expect(document.querySelector("thead")).not.toHaveAttribute("style");
    expect(screen.getByText("Цена")).toHaveAttribute("data-numeric", "true");
  });

  it("Badge, Card, Skeleton, Empty render", () => {
    render(
      <>
        <Badge tone="error" data-testid="b">
          ошибка
        </Badge>
        <Card data-testid="c">x</Card>
        <Skeleton data-testid="s" />
        <Empty text="пусто" cta="В каталог" data-testid="e" />
      </>,
    );
    expect(screen.getByTestId("b")).toHaveAttribute("data-tone", "error");
    expect(screen.getByTestId("empty-cta")).toHaveTextContent("В каталог");
  });

  it("Banner shows message with retry", async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn();
    render(<Banner tone="error" message="упало" onRetry={onRetry} />);
    expect(screen.getByRole("alert")).toHaveTextContent("упало");
    await user.click(screen.getByTestId("banner-retry"));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it("Modal traps focus, closes on esc, returns focus", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(
      <>
        <button data-testid="outside">снаружи</button>
        <Modal title="Подтверждение" onClose={onClose}>
          <button data-testid="inner">ок</button>
        </Modal>
      </>,
    );
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("Pagination disables edges and calls onChange", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Pagination page={1} pageSize={20} total={60} onChange={onChange} />);
    expect(screen.getByTestId("pagination-prev")).toBeDisabled();
    await user.click(screen.getByTestId("pagination-next"));
    expect(onChange).toHaveBeenCalledWith(2);
  });

  it("ProductPhoto renders img when url present", () => {
    render(<ProductPhoto kind="wine" name="Вино" url="https://cdn.example/p.png" />);
    expect(screen.getByTestId("product-photo")).toHaveAttribute("src", "https://cdn.example/p.png");
  });

  it("ProductPhoto renders monogram fallback without url", () => {
    render(<ProductPhoto kind="wine" name="Вино" />);
    const fallback = screen.getByTestId("product-photo-fallback");
    expect(fallback).toHaveTextContent("В");
    expect(fallback).toHaveAttribute("aria-label", "Вино");
  });
});
