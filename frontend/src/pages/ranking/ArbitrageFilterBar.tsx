import { useState } from 'react';
import {
  Box,
  TextField,
  Select,
  MenuItem,
  FormControl,
  InputLabel,
  Chip,
  IconButton,
  Collapse,
  Stack,
  InputAdornment,
  Typography,
  Button,
} from '@mui/material';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import ExpandLessIcon from '@mui/icons-material/ExpandLess';
import StarIcon from '@mui/icons-material/Star';
import StarBorderIcon from '@mui/icons-material/StarBorder';
import type { GoodsPriceFilter } from '../../hooks/useArbitrage';

const TYPES = ['匕首', '手套', '步枪', '狙击步枪', '冲锋枪', '霰弹枪', '手枪', '机枪'];
const RARITIES = ['隐秘', '保密', '受限', '军规级', '工业级', '消费级'];
const EXTERIORS = ['崭新出厂', '略有磨损', '久经沙场', '破损不堪', '战痕累累'];

interface Props {
  filter: GoodsPriceFilter;
  onChange: (f: GoodsPriceFilter) => void;
}

export default function ArbitrageFilterBar({ filter, onChange }: Props) {
  const [showMore, setShowMore] = useState(false);

  const update = (patch: Partial<GoodsPriceFilter>) => onChange({ ...filter, ...patch });

  const toggleArr = (arr: string[] | undefined, val: string): string[] => {
    if (!arr) return [val];
    return arr.includes(val) ? arr.filter((v) => v !== val) : [...arr, val];
  };

  return (
    <Box sx={{ mb: 2 }}>
      <Stack direction="row" spacing={1.5} alignItems="center" flexWrap="wrap" useFlexGap>
        <TextField
          size="small"
          label="买入价 ≥"
          type="number"
          sx={{ width: 110 }}
          value={filter.buyPriceMin ?? ''}
          onChange={(e) =>
            update({ buyPriceMin: e.target.value ? Number(e.target.value) : undefined })
          }
        />
        <TextField
          size="small"
          label="卖出价 ≤"
          type="number"
          sx={{ width: 110 }}
          value={filter.sellPriceMax ?? ''}
          onChange={(e) =>
            update({ sellPriceMax: e.target.value ? Number(e.target.value) : undefined })
          }
        />
        <TextField
          size="small"
          label="最低价差率 %"
          type="number"
          sx={{ width: 120 }}
          value={filter.spreadRateMin ?? ''}
          onChange={(e) =>
            update({ spreadRateMin: e.target.value ? Number(e.target.value) : undefined })
          }
        />
        <FormControl size="small" sx={{ minWidth: 90 }}>
          <InputLabel>排序</InputLabel>
          <Select
            value={filter.sortBy}
            label="排序"
            onChange={(e) => update({ sortBy: e.target.value })}
          >
            <MenuItem value="spread_rate">价差率</MenuItem>
            <MenuItem value="spread">价差金额</MenuItem>
            <MenuItem value="buy_price">买入价</MenuItem>
            <MenuItem value="lease_annual">租赁收益率</MenuItem>
            <MenuItem value="rank_num">排名</MenuItem>
            <MenuItem value="updated">更新时间</MenuItem>
          </Select>
        </FormControl>
        <IconButton
          size="small"
          onClick={() => update({ sortDir: filter.sortDir === 'asc' ? 'desc' : 'asc' })}
        >
          <Typography variant="caption">{filter.sortDir === 'desc' ? '↓降序' : '↑升序'}</Typography>
        </IconButton>
        <IconButton onClick={() => update({ isStarred: filter.isStarred ? undefined : true })}>
          {filter.isStarred ? <StarIcon color="warning" /> : <StarBorderIcon />}
        </IconButton>
        <Button
          size="small"
          endIcon={showMore ? <ExpandLessIcon /> : <ExpandMoreIcon />}
          onClick={() => setShowMore(!showMore)}
        >
          更多筛选
        </Button>
      </Stack>

      <Collapse in={showMore}>
        <Stack spacing={2} sx={{ mt: 2 }}>
          <Stack direction="row" spacing={1.5} flexWrap="wrap" useFlexGap>
            <TextField
              size="small"
              label="买入价 ≤"
              type="number"
              sx={{ width: 110 }}
              value={filter.buyPriceMax ?? ''}
              onChange={(e) =>
                update({ buyPriceMax: e.target.value ? Number(e.target.value) : undefined })
              }
            />
            <TextField
              size="small"
              label="卖出价 ≥"
              type="number"
              sx={{ width: 110 }}
              value={filter.sellPriceMin ?? ''}
              onChange={(e) =>
                update({ sellPriceMin: e.target.value ? Number(e.target.value) : undefined })
              }
            />
            <TextField
              size="small"
              label="价差金额 ≥"
              type="number"
              sx={{ width: 120 }}
              value={filter.spreadMin ?? ''}
              onChange={(e) =>
                update({ spreadMin: e.target.value ? Number(e.target.value) : undefined })
              }
            />
            <TextField
              size="small"
              label="价差率 ≤"
              type="number"
              sx={{ width: 110 }}
              value={filter.spreadRateMax ?? ''}
              onChange={(e) =>
                update({ spreadRateMax: e.target.value ? Number(e.target.value) : undefined })
              }
            />
          </Stack>

          <Stack direction="row" spacing={1.5} flexWrap="wrap" useFlexGap>
            <TextField
              size="small"
              label="在售数量 ≥"
              type="number"
              sx={{ width: 120 }}
              value={filter.sellNumMin ?? ''}
              onChange={(e) =>
                update({ sellNumMin: e.target.value ? Number(e.target.value) : undefined })
              }
            />
            <TextField
              size="small"
              label="求购数量 ≥"
              type="number"
              sx={{ width: 120 }}
              value={filter.buyNumMin ?? ''}
              onChange={(e) =>
                update({ buyNumMin: e.target.value ? Number(e.target.value) : undefined })
              }
            />
            <TextField
              size="small"
              label="租赁收益率 ≥"
              type="number"
              sx={{ width: 120 }}
              value={filter.leaseAnnualMin ?? ''}
              InputProps={{ endAdornment: <InputAdornment position="end">%</InputAdornment> }}
              onChange={(e) =>
                update({ leaseAnnualMin: e.target.value ? Number(e.target.value) : undefined })
              }
            />
          </Stack>

          <Box>
            <Typography variant="caption" color="text.secondary" sx={{ mr: 1 }}>
              类型:
            </Typography>
            {TYPES.map((t) => (
              <Chip
                key={t}
                label={t}
                size="small"
                sx={{ m: 0.25 }}
                color={filter.types?.includes(t) ? 'primary' : 'default'}
                onClick={() => update({ types: toggleArr(filter.types, t) })}
              />
            ))}
          </Box>
          <Box>
            <Typography variant="caption" color="text.secondary" sx={{ mr: 1 }}>
              稀有度:
            </Typography>
            {RARITIES.map((r) => (
              <Chip
                key={r}
                label={r}
                size="small"
                sx={{ m: 0.25 }}
                color={filter.rarities?.includes(r) ? 'primary' : 'default'}
                onClick={() => update({ rarities: toggleArr(filter.rarities, r) })}
              />
            ))}
          </Box>
          <Box>
            <Typography variant="caption" color="text.secondary" sx={{ mr: 1 }}>
              磨损:
            </Typography>
            {EXTERIORS.map((e) => (
              <Chip
                key={e}
                label={e}
                size="small"
                sx={{ m: 0.25 }}
                color={filter.exteriors?.includes(e) ? 'primary' : 'default'}
                onClick={() => update({ exteriors: toggleArr(filter.exteriors, e) })}
              />
            ))}
          </Box>
        </Stack>
      </Collapse>
    </Box>
  );
}
