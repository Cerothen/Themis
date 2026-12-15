import {
  Badge,
  Group,
  Progress,
  SegmentedControl,
  Select,
  Stack,
  Table,
  Text,
} from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api, unwrap } from "../api/client";
import { useChildren } from "../api/hooks";

const TYPE_LABELS: Record<string, string> = {
  arithmetic: "Arithmetic",
  missing_number: "Missing numbers",
  patterns: "Number patterns",
  fractions: "Compare",
  word_problems: "Word problems",
  spelling: "Spelling",
  measurement: "Measurement",
  shapes: "Shapes",
};
const label = (t: string) => TYPE_LABELS[t] ?? t;
const pct = (a: number, b: number) => (b ? Math.round((a / b) * 100) : 0);

/** How children did on earning questions: accuracy per question type, and their latest answers. */
export function LearningReport() {
  const children = useChildren().data?.items ?? [];
  const [days, setDays] = useState("7");
  const [child, setChild] = useState<string | null>(null);
  const childId = child ?? children[0]?.id ?? null;
  const name = (id: string) =>
    children.find((c) => c.id === id)?.name ?? "Removed child";

  const report = useQuery({
    queryKey: ["learning", days],
    queryFn: () =>
      unwrap(
        api.GET("/api/v1/reports/learning", {
          params: { query: { days: Number(days) } },
        }),
      ),
  });
  const attempts = useQuery({
    queryKey: ["attempts", childId],
    queryFn: () =>
      unwrap(
        api.GET("/api/v1/children/{id}/questions/attempts", {
          params: { path: { id: childId! }, query: { limit: 30 } },
        }),
      ),
    enabled: !!childId,
  });
  const rows = report.data?.items ?? [];

  return (
    <Stack>
      <SegmentedControl
        w="fit-content"
        value={days}
        onChange={setDays}
        data={[
          { value: "1", label: "Today" },
          { value: "7", label: "7 days" },
          { value: "30", label: "30 days" },
        ]}
      />
      {rows.length === 0 ? (
        <Text size="sm" c="dimmed">
          No earning questions answered in this period. Turn earning on in a
          child's Schedules › Earning and in a flexible window.
        </Text>
      ) : (
        <Table>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Child</Table.Th>
              <Table.Th>Questions</Table.Th>
              <Table.Th>Answered</Table.Th>
              <Table.Th w={220}>Right</Table.Th>
              <Table.Th>Skipped</Table.Th>
              <Table.Th>Avg time</Table.Th>
              <Table.Th>Earned</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {rows.map((r) => (
              <Table.Tr key={r.childId + r.type}>
                <Table.Td>{name(r.childId)}</Table.Td>
                <Table.Td>{label(r.type)}</Table.Td>
                <Table.Td>{r.answered}</Table.Td>
                <Table.Td>
                  {r.answered === 0 ? (
                    "—"
                  ) : (
                    <Group gap="xs" wrap="nowrap">
                      <Progress
                        value={pct(r.correct, r.answered)}
                        w={120}
                        color={
                          pct(r.correct, r.answered) >= 70 ? "green" : "yellow"
                        }
                      />
                      <Text size="sm">{pct(r.correct, r.answered)}%</Text>
                    </Group>
                  )}
                </Table.Td>
                <Table.Td>{r.skipped}</Table.Td>
                <Table.Td>
                  {r.answered ? `${(r.avgAnswerMs / 1000).toFixed(1)} s` : "—"}
                </Table.Td>
                <Table.Td>{Math.round(r.earnedSeconds / 60)} min</Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
      <Group justify="space-between" mt="md">
        <Text fw={500}>Latest answers</Text>
        <Select
          data={children.map((c) => ({ value: c.id, label: c.name }))}
          value={childId}
          onChange={setChild}
          placeholder="Child"
          w={200}
          allowDeselect={false}
        />
      </Group>
      <Table verticalSpacing={4}>
        <Table.Tbody>
          {(attempts.data?.items ?? []).map((a) => (
            <Table.Tr key={a.id}>
              <Table.Td>
                <Text size="xs" c="dimmed">
                  {new Date(a.answeredAt).toLocaleString()}
                </Text>
              </Table.Td>
              <Table.Td>
                <Text size="sm" style={{ whiteSpace: "pre-line" }}>
                  {a.prompt}
                </Text>
                <Text size="xs" c="dimmed">
                  {label(a.type)}, grade {a.grade}
                </Text>
              </Table.Td>
              <Table.Td>
                {a.outcome === "skipped" ? (
                  <Badge color="gray" variant="light">
                    Skipped
                  </Badge>
                ) : (
                  <Badge
                    color={a.outcome === "correct" ? "green" : "red"}
                    variant="light"
                  >
                    {a.outcome === "correct"
                      ? `Right: ${a.given}`
                      : `Answered ${a.given}, was ${a.expected}`}
                  </Badge>
                )}
              </Table.Td>
              <Table.Td>
                <Text size="xs">
                  {a.creditedSeconds
                    ? `+${Math.round(a.creditedSeconds / 60)} min`
                    : ""}
                </Text>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Stack>
  );
}
