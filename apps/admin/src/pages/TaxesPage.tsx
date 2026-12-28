import React, { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Trash2 } from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { useStoreSession } from '@/lib/store-context';
import type { TaxRule } from '@/lib/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import {
  ConfirmActionDialog,
  EmptyState,
  InlineBanner,
  LoadingRows,
  PageHeader,
} from '@/components/shared/ui-states';

export function TaxesPage() {
  const { store, canManage } = useStoreSession();
  const qc = useQueryClient();

  const [taxInclusive, setTaxInclusive] = useState(false);
  const [feedback, setFeedback] = useState<{ tone: 'success' | 'error'; msg: string } | null>(null);

  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<TaxRule | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<TaxRule | null>(null);
  const [name, setName] = useState('');
  const [ratePercent, setRatePercent] = useState('10.00');
  const [countryCode, setCountryCode] = useState('US');
  const [regionCode, setRegionCode] = useState('');
  const [postalPattern, setPostalPattern] = useState('');
  const [appliesTo, setAppliesTo] = useState<'all' | 'products' | 'categories'>('all');
  const [selectedCategoryIds, setSelectedCategoryIds] = useState<string[]>([]);
  const [applyToShipping, setApplyToShipping] = useState(false);
  const [priority, setPriority] = useState('0');
  const [enabled, setEnabled] = useState(true);
  const [formError, setFormError] = useState('');

  const settingsQuery = useQuery({
    queryKey: ['store', store.id, 'pricing-settings'],
    queryFn: () => adminApi.getPricingSettings(store.id),
  });
  const rulesQuery = useQuery({
    queryKey: ['store', store.id, 'tax-rules'],
    queryFn: () => adminApi.listTaxRules(store.id),
  });
  const categoriesQuery = useQuery({
    queryKey: ['store', store.id, 'categories'],
    queryFn: () => adminApi.listCategories(store.id),
  });

  useEffect(() => {
    if (settingsQuery.data?.settings) {
      setTaxInclusive(settingsQuery.data.settings.tax_inclusive);
    }
  }, [settingsQuery.data]);

  const toggleInclusiveMutation = useMutation({
    mutationFn: (next: boolean) => adminApi.updatePricingSettings(store.id, { tax_inclusive: next }),
    onSuccess: (res) => {
      setTaxInclusive(res.settings.tax_inclusive);
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'pricing-settings'] });
      setFeedback({ tone: 'success', msg: 'Tax pricing mode saved.' });
    },
    onError: (err) => setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Update failed.' }),
  });

  const saveRuleMutation = useMutation({
    mutationFn: ({ id, payload }: { id?: string; payload: Record<string, unknown> }) =>
      id ? adminApi.updateTaxRule(store.id, id, payload) : adminApi.createTaxRule(store.id, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'tax-rules'] });
      setDialogOpen(false);
      setEditing(null);
      setFeedback({ tone: 'success', msg: 'Tax rule saved.' });
    },
    onError: (err) => setFormError(err instanceof Error ? err.message : 'Unable to save tax rule.'),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => adminApi.deleteTaxRule(store.id, id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['store', store.id, 'tax-rules'] });
      setDeleteTarget(null);
      setFeedback({ tone: 'success', msg: 'Tax rule deleted.' });
    },
    onError: (err) => {
      setDeleteTarget(null);
      setFeedback({ tone: 'error', msg: err instanceof Error ? err.message : 'Delete failed.' });
    },
  });

  function openCreate() {
    setEditing(null);
    setName('');
    setRatePercent('8.25');
    setCountryCode('US');
    setRegionCode('');
    setPostalPattern('');
    setAppliesTo('all');
    setSelectedCategoryIds([]);
    setApplyToShipping(false);
    setPriority('0');
    setEnabled(true);
    setFormError('');
    setDialogOpen(true);
  }

  function openEdit(rule: TaxRule) {
    setEditing(rule);
    setName(rule.name);
    setRatePercent(rule.rate_percent);
    setCountryCode(rule.country_code);
    setRegionCode(rule.region_code ?? '');
    setPostalPattern(rule.postal_pattern ?? '');
    setAppliesTo(rule.applies_to);
    setSelectedCategoryIds(rule.category_ids ?? []);
    setApplyToShipping(rule.apply_to_shipping);
    setPriority(String(rule.priority));
    setEnabled(rule.enabled);
    setFormError('');
    setDialogOpen(true);
  }

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFormError('');
    if (!name.trim() || !countryCode.trim() || !ratePercent.trim()) {
      setFormError('Rule name, ISO country code, and percentage rate are required.');
      return;
    }
    saveRuleMutation.mutate({
      id: editing?.id,
      payload: {
        name: name.trim(),
        rate_percent: ratePercent.trim(),
        country_code: countryCode.trim().toUpperCase(),
        region_code: regionCode.trim().toUpperCase(),
        postal_pattern: postalPattern.trim(),
        applies_to: appliesTo,
        category_ids: appliesTo === 'categories' ? selectedCategoryIds : [],
        apply_to_shipping: applyToShipping,
        priority: Number.parseInt(priority || '0', 10) || 0,
        enabled,
      },
    });
  }

  const rules = rulesQuery.data?.tax_rules ?? [];
  const categories = categoriesQuery.data?.categories ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Taxes"
        description="Configure store-scoped tax rules, jurisdiction matching, and tax-inclusive vs. tax-exclusive pricing."
        actions={
          canManage ? (
            <Button size="sm" onClick={openCreate}>
              <Plus className="h-4 w-4" />
              New tax rule
            </Button>
          ) : undefined
        }
      />

      <InlineBanner
        tone="warning"
        title="Merchant compliance responsibility"
        message="Arbah does not determine statutory tax obligations automatically. Store owners are responsible for configuring legally accurate rates, jurisdictions, and tax-inclusive behavior."
      />

      {feedback && <InlineBanner tone={feedback.tone} message={feedback.msg} />}

      <Card>
        <CardHeader>
          <CardTitle>Tax pricing display</CardTitle>
          <CardDescription>
            Choose whether product catalog prices already include applicable taxes or add tax at checkout.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <label className="flex items-center gap-3 text-sm cursor-pointer">
            <Switch
              disabled={!canManage || toggleInclusiveMutation.isPending}
              checked={taxInclusive}
              onCheckedChange={(checked) => toggleInclusiveMutation.mutate(checked)}
            />
            <span>
              <strong>{taxInclusive ? 'Tax-inclusive pricing enabled' : 'Tax-exclusive pricing enabled'}</strong>
              <span className="block text-xs text-muted-foreground">
                {taxInclusive
                  ? 'Catalog prices include tax; checkout extracts the tax portion for reporting.'
                  : 'Tax is calculated on top of discounted subtotal and eligible shipping.'}
              </span>
            </span>
          </label>
        </CardContent>
      </Card>

      {rulesQuery.isLoading ? (
        <LoadingRows rows={4} />
      ) : rulesQuery.isError ? (
        <InlineBanner tone="error" message={rulesQuery.error instanceof Error ? rulesQuery.error.message : 'Unable to load tax rules.'} />
      ) : rules.length === 0 ? (
        <EmptyState
          title="No tax rules configured"
          description="Add jurisdiction tax rules to apply exact server-side tax calculations during checkout."
        />
      ) : (
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Rule</TableHead>
                <TableHead>Jurisdiction</TableHead>
                <TableHead>Scope</TableHead>
                <TableHead className="text-end">Rate</TableHead>
                <TableHead>Shipping</TableHead>
                <TableHead>Status</TableHead>
                {canManage && <TableHead className="text-end">Actions</TableHead>}
              </TableRow>
            </TableHeader>
            <TableBody>
              {rules.map((r) => (
                <TableRow key={r.id}>
                  <TableCell className="font-medium">{r.name}</TableCell>
                  <TableCell className="font-mono text-xs">
                    {[r.country_code, r.region_code, r.postal_pattern].filter(Boolean).join(' · ')}
                  </TableCell>
                  <TableCell className="text-xs capitalize text-muted-foreground">{r.applies_to}</TableCell>
                  <TableCell className="text-end tabular-nums font-medium">{r.rate_percent}%</TableCell>
                  <TableCell className="text-xs text-muted-foreground">
                    {r.apply_to_shipping ? 'Taxed' : 'Excluded'}
                  </TableCell>
                  <TableCell>
                    <Badge variant={r.enabled ? 'success' : 'outline'}>{r.enabled ? 'Enabled' : 'Disabled'}</Badge>
                  </TableCell>
                  {canManage && (
                    <TableCell className="text-end">
                      <div className="inline-flex items-center gap-1">
                        <Button size="sm" variant="ghost" onClick={() => openEdit(r)}>
                          Edit
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          aria-label={`Delete tax rule ${r.name}`}
                          onClick={() => setDeleteTarget(r)}
                        >
                          <Trash2 className="h-3.5 w-3.5 text-destructive" />
                        </Button>
                      </div>
                    </TableCell>
                  )}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>
      )}

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-w-lg">
          <DialogHeader>
            <DialogTitle>{editing ? `Edit ${editing.name}` : 'New tax rule'}</DialogTitle>
            <DialogDescription>Historical orders snapshot applied tax rules so future edits never mutate past receipts.</DialogDescription>
          </DialogHeader>
          <form onSubmit={handleSubmit} className="space-y-4">
            {formError && <InlineBanner tone="error" message={formError} />}
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="tax-name">Rule name</Label>
                <Input id="tax-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="State VAT" required />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="tax-rate">Rate (%)</Label>
                <Input id="tax-rate" value={ratePercent} onChange={(e) => setRatePercent(e.target.value)} required />
              </div>
            </div>

            <div className="grid grid-cols-3 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="tax-country">Country (ISO)</Label>
                <Input
                  id="tax-country"
                  className="font-mono text-xs uppercase"
                  maxLength={2}
                  value={countryCode}
                  onChange={(e) => setCountryCode(e.target.value.toUpperCase())}
                  required
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="tax-region">Region (opt.)</Label>
                <Input
                  id="tax-region"
                  className="font-mono text-xs uppercase"
                  value={regionCode}
                  onChange={(e) => setRegionCode(e.target.value.toUpperCase())}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="tax-postal">Postal prefix</Label>
                <Input
                  id="tax-postal"
                  className="font-mono text-xs"
                  value={postalPattern}
                  onChange={(e) => setPostalPattern(e.target.value)}
                />
              </div>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label htmlFor="tax-scope">Applies to</Label>
                <Select value={appliesTo} onValueChange={(v) => setAppliesTo(v as typeof appliesTo)}>
                  <SelectTrigger id="tax-scope">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="all">All catalog items</SelectItem>
                    <SelectItem value="categories">Specific categories</SelectItem>
                    <SelectItem value="products">Specific product IDs</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="tax-prio">Priority</Label>
                <Input id="tax-prio" type="number" value={priority} onChange={(e) => setPriority(e.target.value)} />
              </div>
            </div>

            {appliesTo === 'categories' && categories.length > 0 && (
              <div className="space-y-1.5">
                <Label>Eligible categories</Label>
                <div className="flex flex-wrap gap-1.5">
                  {categories.map((cat) => {
                    const active = selectedCategoryIds.includes(cat.id);
                    return (
                      <button
                        key={cat.id}
                        type="button"
                        onClick={() =>
                          setSelectedCategoryIds((prev) =>
                            prev.includes(cat.id) ? prev.filter((x) => x !== cat.id) : [...prev, cat.id],
                          )
                        }
                        className={`px-2.5 py-1 rounded-sm border text-xs ${
                          active ? 'bg-primary text-primary-foreground border-primary' : 'bg-card border-border'
                        }`}
                      >
                        {cat.name}
                      </button>
                    );
                  })}
                </div>
              </div>
            )}

            <div className="flex flex-wrap gap-5 pt-1 text-sm">
              <label className="flex items-center gap-2 cursor-pointer">
                <Switch checked={applyToShipping} onCheckedChange={setApplyToShipping} />
                Apply to shipping charges
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
                <Switch checked={enabled} onCheckedChange={setEnabled} />
                Rule enabled
              </label>
            </div>

            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setDialogOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={saveRuleMutation.isPending}>
                {saveRuleMutation.isPending ? 'Saving…' : 'Save tax rule'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmActionDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        title={`Delete tax rule ${deleteTarget?.name ?? ''}?`}
        description="Future checkouts will no longer apply this tax rate."
        confirmLabel="Delete rule"
        busy={deleteMutation.isPending}
        onConfirm={() => deleteTarget && deleteMutation.mutate(deleteTarget.id)}
      />
    </div>
  );
}
