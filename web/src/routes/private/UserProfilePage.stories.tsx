import type { Meta, StoryObj } from "@storybook/react-vite";
import { makeAddress, makeBuyer, makeProfile } from "@/test/factories";
import { UserProfileView } from "@/routes/private/UserProfilePage";

const user = makeBuyer();
const profile = makeProfile(user.id);

const meta = {
  component: UserProfileView,
  args: { user, profile, addresses: [] },
} satisfies Meta<typeof UserProfileView>;

export default meta;
type Story = StoryObj<typeof meta>;

export const WithAddresses: Story = {
  args: {
    addresses: [
      makeAddress("a-1"),
      makeAddress("a-2", {
        label: "Офис",
        line: "ул. Примерная, 5",
        is_default: false,
      }),
    ],
  },
};

export const EmptyAddresses: Story = {
  args: { addresses: [] },
};

export const NoAvatarUnverified: Story = {
  args: {
    profile: { ...profile, avatar_url: undefined, age_verified: false },
    addresses: [],
  },
};
