import UpdateIcon from "@mui/icons-material/Update";
import Breadcrumbs from "@mui/material/Breadcrumbs";
import Chip from "@mui/material/Chip";
import Link from "@mui/material/Link";
import Stack from "@mui/material/Stack";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";

type HeaderProps = {
  title: string;
  subtitle?: string;
  organization?: string;
  /**
   * StaticVersion only: ISO timestamp of the JSON snapshot this build was
   * generated from. The live backend reports freshness per request instead.
   */
  dataAsOf?: string | null;
};

function formatSnapshotTime(iso: string): string | null {
  const when = new Date(iso);
  if (Number.isNaN(when.getTime())) return null;
  return when.toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
}

export function Header({ title, subtitle, organization, dataAsOf }: HeaderProps) {
  const snapshotLabel = dataAsOf ? formatSnapshotTime(dataAsOf) : null;

  return (
    <Stack spacing={1}>
      <Breadcrumbs aria-label="breadcrumb">
        <Link underline="hover" color="inherit" href="#">
          Dashboard
        </Link>
        <Typography color="text.primary">{title}</Typography>
      </Breadcrumbs>
      <Stack direction="row" spacing={1.5} sx={{ alignItems: "center", flexWrap: "wrap" }}>
        <Typography component="h1" variant="h4" sx={{ fontWeight: 700 }}>
          {title}
        </Typography>
        {organization && (
          <Chip label={organization} size="small" color="primary" variant="outlined" sx={{ fontWeight: 600 }} />
        )}
        {snapshotLabel && (
          <Tooltip title="This dashboard is a static snapshot. It is rebuilt on a schedule, so figures are not live.">
            <Chip
              icon={<UpdateIcon />}
              label={`Data as of ${snapshotLabel}`}
              size="small"
              variant="outlined"
            />
          </Tooltip>
        )}
      </Stack>
      {subtitle && (
        <Typography variant="body2" color="text.secondary" sx={{ maxWidth: 720 }}>
          {subtitle}
        </Typography>
      )}
    </Stack>
  );
}
